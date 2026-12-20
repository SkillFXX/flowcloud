package media

import (
	"context"
	"fmt"
	"math"
	"path"
	"strings"
	"time"
)

// Formats dans lesquels ExifTool sait écrire sans risque.
var writable = map[string]bool{".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".heic": true, ".heif": true,
	".avif": true, ".tif": true, ".tiff": true, ".mp4": true, ".mov": true, ".m4v": true}

func Writable(name string) bool { return writable[strings.ToLower(path.Ext(name))] }

// Edit décrit les changements ; un champ nil reste tel quel.
type Edit struct {
	Taken       *time.Time
	Position    bool // modifier la position : Lat et Lon nil pour l'effacer
	Lat, Lon    *float64
	Description *string
}

// Write produit dst, copie de src avec les métadonnées modifiées. src n'est pas touché.
func Write(ctx context.Context, src, dst string, e Edit) error {
	video, _ := Kind(src)
	var args []string
	set := func(tag, value string) { args = append(args, "-"+tag+"="+value) }
	if e.Taken != nil {
		at := e.Taken.Format("2006:01:02 15:04:05")
		if video {
			args = append(args, "-api", "QuickTimeUTC")
			set("QuickTime:CreateDate", at)
			set("Keys:CreationDate", at)
		} else {
			set("DateTimeOriginal", at)
			set("CreateDate", at)
		}
	}
	if e.Position {
		lat, lon := "", ""
		latRef, lonRef := "", ""
		if e.Lat != nil && e.Lon != nil {
			lat, lon = fmt.Sprint(math.Abs(*e.Lat)), fmt.Sprint(math.Abs(*e.Lon))
			latRef, lonRef = "N", "E"
			if *e.Lat < 0 {
				latRef = "S"
			}
			if *e.Lon < 0 {
				lonRef = "W"
			}
		}
		if video {
			value := ""
			if e.Lat != nil && e.Lon != nil {
				value = fmt.Sprintf("%v, %v", *e.Lat, *e.Lon)
			}
			set("Keys:GPSCoordinates", value)
			set("UserData:GPSCoordinates", value)
		} else {
			set("GPSLatitude", lat)
			set("GPSLatitudeRef", latRef)
			set("GPSLongitude", lon)
			set("GPSLongitudeRef", lonRef)
		}
	}
	if e.Description != nil {
		if video {
			set("Keys:Description", *e.Description)
		} else {
			set("XMP-dc:Description", *e.Description)
			set("EXIF:ImageDescription", *e.Description)
		}
	}
	args = append(args, "-api", "LargeFileSupport=1", "-o", dst, src)
	_, err := run(ctx, 10*time.Minute, "exiftool", args...)
	return err
}
