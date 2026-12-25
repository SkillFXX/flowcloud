// Package media fabrique les vignettes des images, vidéos et PDF avec libvips et FFmpeg.
package media

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path"
	"runtime"
	"strconv"
	"strings"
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

// Kind indique si un nom désigne une image ou une vidéo prise en charge.
func Kind(name string) (video, ok bool) {
	if strings.HasPrefix(path.Base(name), ".") { // fichiers temporaires des outils de copie
		return false, false
	}
	video, ok = kinds[strings.ToLower(path.Ext(name))]
	return
}

// threads limite les cœurs de chaque outil : la moitié de la machine.
var threads = strconv.Itoa(max(1, runtime.NumCPU()/2))

func run(ctx context.Context, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = append(os.Environ(), "VIPS_CONCURRENCY="+threads)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := stderr.String()
		return fmt.Errorf("%s : %w %s", name, err, msg[max(0, len(msg)-300):])
	}
	return nil
}

// Thumbnail crée une petite vignette (image, vidéo ou première page d'un PDF).
func Thumbnail(ctx context.Context, file string, video bool, dst string) error {
	if video {
		frame := dst + ".frame.jpg"
		defer os.Remove(frame)
		if err := run(ctx, "ffmpeg", frameArgs(file, frame)...); err != nil {
			return err
		}
		file = frame
	}
	if err := isPicture(file); err != nil {
		return err
	}
	if err := run(ctx, "vipsthumbnail", file, "--size", "400x400>", "-o", dst+"[Q=75]"); err != nil {
		return err
	}
	_, err := os.Stat(dst)
	return err
}
