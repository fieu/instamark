# Instamark

Drop in one or more videos, type a text or pick an image (SVG, PNG, JPG or BMP),
and get watermarked copies next to the originals or in a folder you choose. A
native app for macOS and Windows in Go, made with [MyGo](https://mygo.run/docs).

Dropping a folder adds every video in it and its subfolders, except hidden files
and earlier exports (`*-instamark.mp4`).

```sh
go tool mygo dev      # run, rebuilding on changes
go test ./...
go tool mygo build -platform darwin/universal,windows/amd64    # package in build/
```

The Windows installer needs NSIS: `brew install makensis`. If `makensis`
fails with `std::bad_alloc`, set a locale first: `export LANG=en_US.UTF-8`.

Pushing a tag such as `v1.2.0` runs the tests, builds both apps with that
version, and publishes them as a GitHub release
(`.github/workflows/release.yml`). It runs on Linux, which cannot make disk
images, so the Mac app comes as a `.zip`. Windows gets
the installer and the app's `.exe` by itself. Pushes to
`master` and pull requests run the same tests and builds without publishing.

The watermark and its settings are saved as they change, in `settings.json` in
the app's data directory, and restored on the next launch. Watermarks saved under
a name are in `watermarks.json` beside it.

⌘O adds videos, ⌘Return exports, ⌘Z brings back what was last removed or deleted,
and the arrow keys nudge the watermark once the preview is clicked, ten times as
far with Shift. On Windows it is Ctrl instead of ⌘.

A video can be trimmed: move along its timeline and set the start and the end
there, with the buttons or the I and O keys. The arrow keys move along it by up
to a second, ten times as far with Shift. Each video in the list has its own
trim, which lasts until the app closes (`trim.go`).

Exports are H.264 and AAC in an `.mp4`, named `<video>-instamark.mp4`. HDR videos
(HLG and PQ) stay HDR, as 10-bit HEVC. With a file size limit, or an ffmpeg
without `libx265`, they become ordinary H.264 ones (`hdr.go`). Dolby Vision's
extra data is not kept.

The Fast speed encodes with the video chip: VideoToolbox on a Mac; NVENC,
Quick Sync or AMF on Windows. Where none works, the processor does it
(`codec.go`).

The file size limit is one of the menu's, or any whole number from 8 to 250 MB.
With a file size limit, a video is encoded in two passes at the bitrate that
fills it. The picture, and frame rates above 30, are reduced as far as that
bitrate needs to look sharp (`fitIn` in `encode.go`). The file's size is
checked before it is saved.

## Fonts

The fonts in `fonts/` are from [Google Fonts](https://github.com/google/fonts)
and built into the app. Their licenses, the SIL Open Font License or Apache
2.0, are in `fonts/licenses` and ship with it. To add one, put its file and
license there and add it to the list in `fonts.go`.

## Sounds

The sounds in `sounds/` are the Studio set's success, warning and error from
[UI SFX](https://uisfx.com), in the public domain (CC0), converted to WAV.

The heart in `icons/` is from [Tabler Icons](https://github.com/tabler/tabler-icons),
under the MIT license, which ships with the fonts'.

## ffmpeg

Instamark uses the ffmpeg installed on the machine if it has `libx264`.
Otherwise it downloads a static build of ffmpeg 9.1 from
[Martin Riedl](https://ffmpeg.martin-riedl.de) for macOS or
[Gyan Doshi](https://github.com/GyanD/codexffmpeg/releases/tag/9.1) for Windows,
checks its SHA-256 and keeps it in the app's cache. Those builds are licensed
under the GPL. To test the download and an export with it:

```sh
INSTAMARK_DOWNLOAD=1 go test -run RealDownload .
```

## License

Instamark is under the [MIT license](LICENSE). The fonts, sounds, heart icon and
ffmpeg have their own, as described above.
