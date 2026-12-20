package media

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
)

// Les outils reconnaissent un format à son contenu, pas à son nom : un « .jpg » qui contient du
// SVG serait interprété comme tel. On ne leur confie que de vraies images et des PDF.
func isPicture(file string) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	b := make([]byte, 12)
	n, err := io.ReadFull(f, b)
	if err != nil && err != io.ErrUnexpectedEOF {
		return err
	}
	b = b[:n]
	for _, magic := range []string{"\xff\xd8\xff", "\x89PNG", "GIF8", "II*\x00", "MM\x00*", "II+\x00", "MM\x00+", "%PDF"} {
		if bytes.HasPrefix(b, []byte(magic)) {
			return nil
		}
	}
	if len(b) == 12 && (string(b[4:8]) == "ftyp" || (string(b[:4]) == "RIFF" && string(b[8:]) == "WEBP")) {
		return nil // HEIC, AVIF, WebP
	}
	return fmt.Errorf("le contenu n'est pas celui d'une image")
}

// videoInput : FFmpeg ne lit que de vrais conteneurs vidéo, depuis des fichiers. Il refuse ainsi
// les listes de lecture, qui désigneraient d'autres fichiers ou des adresses réseau.
var videoInput = []string{"-protocol_whitelist", "file", "-format_whitelist", "mov,mp4,m4a,3gp,3g2,mj2,matroska,webm,avi,mpegts"}

// Le dernier élément de after est le fichier produit : le nombre de cœurs de l'encodeur le précède.
func input(before []string, file string, after ...string) []string {
	var threads []string
	if n := Threads.Load(); n > 0 {
		threads = []string{"-threads", strconv.Itoa(int(n))}
	}
	args := slices.Concat(before, threads, videoInput, []string{"-i", file})
	return slices.Concat(args, after[:len(after)-1], threads, after[len(after)-1:])
}
