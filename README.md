<div align="center">

<img src="resources/icon.png" alt="" width="112">

# Instamark

Add a text or image watermark to your videos, one or many at a time.<br>
A native app for macOS and Windows.

**[Download the latest release](https://github.com/fieu/instamark/releases/latest)**

<img src="docs/screenshot.png" alt="The Instamark window: a video with the watermark @yourname at the bottom right, and the controls for its style, placement and export" width="800">

</div>

## Features

- **Text or image:** type a text in the font and color you like, or use an SVG,
  PNG, JPG or BMP.
- **Style:** a shadow or an outline makes text stand out. A watermark can also
  repeat across the whole video.
- **Placement:** pick one of nine places or drag the watermark on the video, and
  set its size, opacity and angle.
- **Saved watermarks:** keep the ones you use often under a name.
- **Many videos at once:** drop in videos, or folders of them.
- **Trimming:** choose where each video starts and ends.
- **HDR:** HLG and PQ videos stay HDR, unless you limit the file size.
- **File size limit:** make files small enough for the site or app you share
  them on.

Your originals are never changed: Instamark saves copies.

## Install

Get the file for your system from the
[latest release](https://github.com/fieu/instamark/releases/latest):

| System | File | |
| --- | --- | --- |
| macOS 13 or later, Apple silicon or Intel | `instamark-…-mac.zip` | Unzip it and move Instamark to Applications |
| Windows 10 or later | `instamark-setup-…-amd64.exe` | Installs the app for your account |
| Windows 10 or later | `instamark-…-amd64.zip` | The app by itself, to run without installing. Unzip it and keep `Instamark.exe` in its folder |

### The first launch

The apps are not signed with a paid developer certificate, so your system may
warn you the first time you open one.

- **macOS** says that it cannot check the app. Close the message, open System
  Settings → Privacy & Security, and click **Open Anyway** next to Instamark. On
  macOS 13 and 14 you can also Control-click the app and choose **Open**.
- **Windows** may show "Windows protected your PC". Click **More info**, then
  **Run anyway**.

### Updates

Instamark looks for a new version soon after it opens, and then once a day. When
there is one, it shows what changed and offers to install it, remind you later, or
skip that version. After installing, it offers to restart, and asks first if an
export is under way. Your settings and saved watermarks are kept.

To look yourself, click **Check for Updates…** at the bottom of the window. On a
Mac it is in the Instamark menu too.

Versions up to 0.1.5 cannot update themselves: install a newer one by hand once.
Instamark must also be able to write to the folder it is in.

## Use

1. Drop videos or folders on the window, or choose videos with the button.
2. Type a text, or choose an image. You can also drop an image on the window.
3. Pick a place for the watermark, or drag it on the video. A repeated one covers
   the whole video instead.
4. Click **Add Watermark**.

The copies are saved next to the originals as `<video>-instamark.mp4`, or in a
folder you choose under **Export**. If that name is taken, the copy gets a number,
as in `<video>-instamark-2.mp4`.

A folder adds every video in it and its subfolders, except hidden files and
earlier exports.

To trim a video, move along its timeline and click **Set Start** or **Set End**.
Each video in the list has its own trim, which lasts until the app closes.

### Keyboard shortcuts

| | macOS | Windows |
| --- | --- | --- |
| Add videos | <kbd>⌘</kbd> <kbd>O</kbd> | <kbd>Ctrl</kbd> <kbd>O</kbd> |
| Export | <kbd>⌘</kbd> <kbd>Return</kbd> | <kbd>Ctrl</kbd> <kbd>Enter</kbd> |
| Undo the last removal, or change to a saved watermark | <kbd>⌘</kbd> <kbd>Z</kbd> | <kbd>Ctrl</kbd> <kbd>Z</kbd> |
| Set the start or the end of the video | <kbd>I</kbd> or <kbd>O</kbd> | <kbd>I</kbd> or <kbd>O</kbd> |
| Move the watermark, after a click on the preview | Arrow keys | Arrow keys |
| Move along the timeline by up to a second, after a click on it | Arrow keys | Arrow keys |
| Move ten times as far | <kbd>Shift</kbd> + arrow keys | <kbd>Shift</kbd> + arrow keys |

### Settings

The watermark and the settings are saved as you change them, and are back at the
next launch. They are in `settings.json`, and saved watermarks in
`watermarks.json`, in this folder:

- macOS: `~/Library/Application Support/Instamark`
- Windows: `%APPDATA%\Instamark`

## Exports

Exports are `.mp4` files with H.264 video and AAC sound.

**HDR** videos (HLG and PQ) become 10-bit HEVC and stay HDR. With a file size
limit, or an ffmpeg without `libx265`, they become ordinary H.264 ones. Dolby
Vision's extra data is not kept.

**Speed** is one of three:

- **Fast** uses the video chip: VideoToolbox on a Mac; NVENC, Quick Sync or AMF on
  Windows. Where none works, the processor does it. Files are larger.
- **Balanced** is the default.
- **Best quality** takes the longest.

**File size** is the original quality, under 10, 20 or 50 MB, or any whole number
from 8 to 250 MB. To fit a limit, Instamark lowers frame rates above
30 to 30 if needed, and shrinks the picture only as far as it must to look sharp.
The processor does this at every speed, usually in two passes, and the file size is
checked before the file is saved.

## ffmpeg

Instamark opens and saves videos with [ffmpeg](https://ffmpeg.org) 9.1, which does
not come with it. If it is not there when the app starts, Instamark asks before
downloading a static build, about 30 MB on a Mac and 120 MB on Windows. The app cannot
be used without it. Files you drop on the window meanwhile open afterwards.

Instamark checks the SHA-256 of the download and keeps ffmpeg in the app's cache, so it
asks again only if that is emptied or a later version of the app needs another build.
It never uses an ffmpeg installed on your computer, as other versions can behave
differently. The builds are from
[Martin Riedl](https://ffmpeg.martin-riedl.de) for macOS and
[Gyan Doshi](https://github.com/GyanD/codexffmpeg/releases/tag/9.1) for Windows.

## Development

Instamark is written in Go with [MyGo](https://mygo.run/docs). You need
[Go](https://go.dev/dl/) 1.27.4 or later, and ffmpeg for the tests that export
videos, which are skipped without it. They use the one in your `PATH`, or the one that
`INSTAMARK_FFMPEG` names. The app itself uses ffmpeg 9.1.

```sh
git clone https://github.com/fieu/instamark.git
cd instamark
go tool mygo dev      # run, rebuilding on changes
go test ./...
```

### Package

```sh
go tool mygo build -platform darwin/universal,windows/amd64
```

This puts the apps in `build/`. The Windows installer is made with NSIS. On a Mac,
install it with `brew install makensis`, and on Debian or Ubuntu with
`sudo apt install nsis`. If `makensis` fails with
`std::bad_alloc`, set a locale first: `export LANG=en_US.UTF-8`.

On Windows, add `-skip-installer`: the installer can only be made on macOS or
Linux for now.

### Release

Pushing a tag such as `v1.2.0` runs the tests, builds both apps with that
version, and publishes them as a GitHub release
([`release.yml`](.github/workflows/release.yml)). It runs on Linux, which cannot
make disk images, so the Mac app comes as a `.zip`. Pushes to `master` and pull
requests run the same tests and builds without publishing.

A release needs:

- A section in [`CHANGELOG.md`](CHANGELOG.md) under its version, as `## 1.2.0`. The
  update window shows it. Without one, the build of the tag fails.
- The secret key that signs updates, in the Actions secret
  `MYGO_UPDATER_PRIVATE_KEY`. Only builds of tags get it, and they fail without it.
  Its public half is `updates.publicKey` in `mygo.json`.

Keep a backup of the secret key, `mygo-update.key`, outside the repo. If it is lost,
installed copies cannot update any more, and anyone who has it can ship code to
them.

Beside the downloads, a release holds the updates: an archive (`.tar.gz`) and a
manifest (`update-….json`) for each system, and small updates from the last versions
(`.delta`). Installed copies look at the latest release, so one marked as a
prerelease is not offered to them.

### Test the ffmpeg download

This downloads ffmpeg and exports a video with it:

```sh
INSTAMARK_DOWNLOAD=1 go test -run RealDownload ./internal/video
```

In PowerShell:

```powershell
$env:INSTAMARK_DOWNLOAD = 1; go test -run RealDownload ./internal/video
```

### Social preview

`docs/social/card.png` is the picture shown with links to this repo. To change it,
edit `card.mjs` there and make it again, which needs [Node.js](https://nodejs.org):

```sh
cd docs/social
npm ci
npm run make
```

Then upload it on GitHub, under Settings → General → Social preview.

### Where things are

| | |
| --- | --- |
| `main.go` | Starts the app |
| `icons` | The app's icon |
| `internal/app` | The window: its state, views, settings, saved watermarks and updates |
| `internal/video` | Opening, trimming and exporting videos, with HDR, the video chip and file size limits |
| `internal/watermark` | Text and image watermarks, where they go, and the fonts |
| `internal/ffmpeg` | Finding, downloading and running ffmpeg |
| `internal/mediatest` | Videos and pictures for the tests |

The window uses the other packages, and none of them uses it. `internal/video` and
`internal/ffmpeg` do not use MyGo.

To add a font, put its file in `internal/watermark/fonts/` and its license in
`licenses/` there, and add it to the list in `internal/watermark/fonts.go`.

## Credits

- **Fonts:** built into the app from `internal/watermark/fonts/`. They are from [Google Fonts](https://github.com/google/fonts), under the SIL
  Open Font License or Apache 2.0. Their licenses are in
  [`internal/watermark/fonts/licenses`](internal/watermark/fonts/licenses) and ship with the app.
- **Sounds:** in `internal/app/sounds/`. They are the success, warning and error of the Studio set from
  [UI SFX](https://uisfx.com), in the public domain (CC0), converted to WAV.
- **Heart icon:** in `internal/app/icons/`, from [Tabler Icons](https://github.com/tabler/tabler-icons),
  under the MIT license, which ships with the fonts'.
- **ffmpeg:** the builds that Instamark downloads are licensed under the GPL.

## License

Instamark is under the [MIT license](LICENSE). The fonts, sounds, heart icon and
ffmpeg have their own, as listed above.
