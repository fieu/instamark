// Instamark adds a text or image watermark to a video.
package main

import (
	"log"

	"instamark/internal/app"
)

func main() {
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
