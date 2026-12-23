# Instamark

Drop in a video, type a text or pick an SVG, and get a watermarked copy next
to the original. A native app for macOS and Windows in Go, made with
[MyGo](https://mygo.run/docs).

```sh
go tool mygo dev      # run, rebuilding on changes
go test ./...
go tool mygo build -platform darwin/universal,windows/amd64    # package in build/
```

Exports are H.264 and AAC in an `.mp4`, named `<video>-instamark.mp4`. HDR
videos are exported as 8-bit video, so their colors may shift.

## ffmpeg

Instamark uses the ffmpeg installed on the machine if it has `libx264`.
Otherwise it downloads a static build from
[ffmpeg-static](https://github.com/eugeneware/ffmpeg-static/releases/tag/b6.1.1),
checks its SHA-256 and keeps it in the app's cache. That build is licensed
under the GPL. To test the download and an export with it:

```sh
INSTAMARK_DOWNLOAD=1 go test -run RealDownload .
```
