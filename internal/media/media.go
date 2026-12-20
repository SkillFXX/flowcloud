// Package media lit les métadonnées et fabrique les miniatures avec ExifTool, libvips
// et FFmpeg.
package media

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

var kinds = map[string]bool{} // extension -> vidéo ?

func init() {
	for _, e := range strings.Fields("jpg jpeg png gif webp heic heif avif tif tiff") {
		kinds["."+e] = false
	}
	for _, e := range strings.Fields("mp4 mov m4v avi mkv webm 3gp mts") {
		kinds["."+e] = true
	}
}

// Kind indique si un nom désigne une photo ou une vidéo prise en charge.
func Kind(name string) (video, ok bool) {
	if strings.HasPrefix(path.Base(name), ".") { // fichiers temporaires des outils de copie
		return false, false
	}
	video, ok = kinds[strings.ToLower(path.Ext(name))]
	return
}

type Info struct {
	Taken         time.Time // zéro si inconnue ; l'heure est celle affichée par l'appareil
	Width, Height int
	Lat, Lon      *float64
	Duration      float64
	Camera        string
	Description   string
}

// Threads limite les cœurs de chaque outil (0 = sans limite).
var Threads atomic.Int32

func run(ctx context.Context, limit time.Duration, name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	if n := Threads.Load(); n > 0 && name == "vipsthumbnail" {
		cmd.Env = append(os.Environ(), "VIPS_CONCURRENCY="+strconv.Itoa(int(n)))
	}
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := stderr.String()
		return out, fmt.Errorf("%s : %w %s", name, err, msg[max(0, len(msg)-300):])
	}
	return out, nil
}

var nameDate = regexp.MustCompile(`((?:19|20)\d{2})[-_]?(\d{2})[-_]?(\d{2})(?:[-_ T]?(\d{2})[-_.h]?(\d{2})[-_.]?(\d{2}))?`)

// DateFromName reconnaît les noms du type IMG_20240712_143000 ou « 2024-07-12 ».
func DateFromName(name string) time.Time {
	m := nameDate.FindStringSubmatch(path.Base(name))
	if m == nil {
		return time.Time{}
	}
	clock := "000000"
	if m[4] != "" {
		clock = m[4] + m[5] + m[6]
	}
	t, err := time.Parse("20060102150405", m[1]+m[2]+m[3]+clock)
	if err != nil || t.After(time.Now().AddDate(0, 0, 2)) {
		return time.Time{}
	}
	return t
}

// Read extrait les métadonnées.
func Read(ctx context.Context, file string) (Info, error) {
	var info Info
	out, err := run(ctx, 2*time.Minute, "exiftool", "-j", "-n", "-api", "QuickTimeUTC", "-api", "LargeFileSupport=1", file)
	if err != nil {
		return info, err
	}
	var all []map[string]any
	if err := json.Unmarshal(out, &all); err != nil || len(all) == 0 {
		return info, errors.New("métadonnées illisibles")
	}
	m := all[0]
	num := func(k string) float64 { v, _ := m[k].(float64); return v }
	str := func(k string) string {
		if v, ok := m[k]; ok {
			return strings.TrimSpace(fmt.Sprint(v))
		}
		return ""
	}
	// CreationDate (iPhone) porte le fuseau du lieu : préférée aux dates UTC des vidéos.
	for _, k := range []string{"DateTimeOriginal", "CreationDate", "CreateDate", "MediaCreateDate"} {
		if s := str(k); len(s) >= 19 {
			if t, err := time.Parse("2006:01:02 15:04:05", s[:19]); err == nil && t.Year() > 1970 {
				info.Taken = t
				break
			}
		}
	}
	info.Width, info.Height = int(num("ImageWidth")), int(num("ImageHeight"))
	if o, r := num("Orientation"), num("Rotation"); (o >= 5 && o <= 8) || r == 90 || r == 270 {
		info.Width, info.Height = info.Height, info.Width
	}
	lat, okLat := m["GPSLatitude"].(float64)
	lon, okLon := m["GPSLongitude"].(float64)
	if okLat && okLon && (lat != 0 || lon != 0) {
		info.Lat, info.Lon = &lat, &lon
	}
	info.Duration = num("Duration")
	info.Camera = strings.TrimSpace(str("Make") + " " + str("Model"))
	if info.Description = str("Description"); info.Description == "" {
		info.Description = str("ImageDescription")
	}
	return info, nil
}

// Thumbnail crée une petite vignette (image, vidéo ou première page d'un PDF).
func Thumbnail(ctx context.Context, file string, video bool, dst string) error {
	if video {
		frame := dst + ".frame.jpg"
		defer os.Remove(frame)
		if _, err := run(ctx, time.Minute, "ffmpeg", input([]string{"-v", "error", "-y"}, file, "-frames:v", "1", frame)...); err != nil {
			return err
		}
		file = frame
	}
	if err := isPicture(file); err != nil {
		return err
	}
	if _, err := run(ctx, time.Minute, "vipsthumbnail", file, "--size", "400x400>", "-o", dst+"[Q=75]"); err != nil {
		return err
	}
	_, err := os.Stat(dst)
	return err
}

// Thumbnails crée la vignette de la grille et l'aperçu plein écran.
func Thumbnails(ctx context.Context, file string, video bool, small, large string) error {
	if video {
		frame := large + ".frame.jpg"
		defer os.Remove(frame)
		var err error
		for _, at := range []string{"1", "0"} { // certaines vidéos durent moins d'une seconde
			_, err = run(ctx, 5*time.Minute, "ffmpeg", input([]string{"-v", "error", "-y", "-ss", at}, file, "-frames:v", "1", frame)...)
			if _, stat := os.Stat(frame); err == nil && stat == nil {
				break
			}
		}
		if err != nil {
			return err
		}
		file = frame
	}
	if err := isPicture(file); err != nil {
		return err
	}
	for _, t := range []struct{ dst, size string }{{large, "2048x2048>"}, {small, "500x500>"}} {
		if _, err := run(ctx, 5*time.Minute, "vipsthumbnail", file, "--size", t.size, "-o", t.dst+"[Q=78]"); err != nil {
			return err
		}
		if _, err := os.Stat(t.dst); err != nil {
			return err
		}
	}
	return nil
}

// Playable indique si les navigateurs lisent la vidéo telle quelle.
func Playable(ctx context.Context, file string) bool {
	switch strings.ToLower(path.Ext(file)) {
	case ".mp4", ".m4v", ".mov", ".webm":
	default:
		return false
	}
	probe := append(append([]string{"-v", "error"}, videoInput...), "-select_streams", "v:0",
		"-show_entries", "stream=codec_name", "-of", "csv=p=0", file)
	out, err := run(ctx, time.Minute, "ffprobe", probe...)
	switch strings.Trim(string(out), " ,\n") {
	case "h264", "vp8", "vp9", "av1":
		return err == nil
	}
	return false
}

// Transcode produit une copie H.264 lisible partout ; l'original n'est pas touché.
func Transcode(ctx context.Context, file, dst string) error {
	tmp := dst + ".tmp.mp4"
	defer os.Remove(tmp)
	if _, err := run(ctx, 2*time.Hour, "ffmpeg", input([]string{"-v", "error", "-y"}, file,
		"-vf", "scale='min(1920,iw)':-2", "-c:v", "libx264", "-preset", "veryfast", "-crf", "23", "-pix_fmt", "yuv420p",
		"-c:a", "aac", "-movflags", "+faststart", tmp)...); err != nil {
		return err
	}
	return os.Rename(tmp, dst)
}
