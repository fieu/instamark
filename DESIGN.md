---
version: alpha
name: Studio
description: The dark look of Instamark, with the video as the brightest thing in the window and amber as its only accent.
colors:
  primary: "#f5a83b"
  primary-hover: "#ffb850"
  primary-pressed: "#dd922a"
  on-primary: "#1c1203"
  stage: "#0c0c0e"
  drop-area: "#141417"
  background: "#17171a"
  surface: "#232327"
  surface-hover: "#2b2b30"
  surface-pressed: "#34343a"
  border: "#2f2f35"
  border-strong: "#5a5a63"
  text: "#f3f1ed"
  text-muted: "#a09da6"
  inverse: "#34343a"
  inverse-text: "#f3f1ed"
  focus: "#f5a83b"
  selection: "#f5a83b55"
  danger: "#ef4444"
  warning: "#f59e0b"
  success: "#22c55e"
  inactive-accent: "#71717a"
  scrollbar: "rgba(255, 255, 255, 0.35)"
  preview-backdrop: "#3a3840"
  heart: "#e0314b"
typography:
  heading-lg:
    fontFamily: Montserrat
    fontSize: 34px
    fontWeight: 600
  heading-md:
    fontFamily: Montserrat
    fontSize: 18px
    fontWeight: 600
  heading-sm:
    fontFamily: Montserrat
    fontSize: 13px
    fontWeight: 600
  body:
    fontFamily: system-ui
    fontSize: 14px
  body-mac:
    fontFamily: system-ui
    fontSize: 13px
  button-main:
    fontFamily: system-ui
    fontSize: 14px
    fontWeight: 600
  notice:
    fontFamily: system-ui
    fontSize: 13px
  small:
    fontFamily: system-ui
    fontSize: 12px
  font-choice:
    fontSize: 16px
rounded:
  thumbnail: 4px
  menu-item: 5px
  fold: 6px
  control: 8px
  button-main: 10px
  video: 12px
  drop-area: 18px
spacing:
  lines: 3px
  tight: 4px
  close: 6px
  row: 8px
  group: 10px
  footer: 12px
  section: 16px
  stage-gap: 18px
  panel-side: 20px
  stage-side: 28px
  label-width: 54px
  panel-width: 280px
components:
  button-main:
    textColor: "{colors.on-primary}"
    typography: "{typography.button-main}"
    rounded: "{rounded.button-main}"
    height: 42px
  button-primary:
    backgroundColor: "{colors.primary}"
    textColor: "{colors.on-primary}"
    rounded: "{rounded.control}"
    padding: 6px 14px
  button-primary-hover:
    backgroundColor: "{colors.primary-hover}"
  button-primary-pressed:
    backgroundColor: "{colors.primary-pressed}"
  button:
    backgroundColor: "{colors.surface}"
    textColor: "{colors.text}"
    rounded: "{rounded.control}"
    padding: 6px 14px
  button-hover:
    backgroundColor: "{colors.surface-hover}"
  button-pressed:
    backgroundColor: "{colors.surface-pressed}"
  button-quiet:
    textColor: "{colors.text}"
    rounded: "{rounded.control}"
    height: 30px
  button-quiet-hover:
    backgroundColor: "{colors.surface-hover}"
  button-quiet-pressed:
    backgroundColor: "{colors.surface-pressed}"
  side-panel:
    backgroundColor: "{colors.background}"
    textColor: "{colors.text}"
    width: "{spacing.panel-width}"
  stage:
    backgroundColor: "{colors.stage}"
    textColor: "{colors.text-muted}"
  drop-area:
    backgroundColor: "{colors.drop-area}"
    textColor: "{colors.text}"
    rounded: "{rounded.drop-area}"
    padding: 24px
  list-row:
    textColor: "{colors.text}"
    rounded: "{rounded.control}"
    height: 44px
  list-row-chosen:
    backgroundColor: "{colors.surface-pressed}"
  list-row-thumbnail:
    backgroundColor: "{colors.surface-pressed}"
    rounded: "{rounded.thumbnail}"
    width: 64px
    height: 36px
  list-row-saved:
    textColor: "{colors.success}"
  position-picker:
    backgroundColor: "{colors.surface}"
    rounded: "{rounded.video}"
    padding: 4px
    height: 88px
  position-picker-place:
    backgroundColor: "{colors.border-strong}"
    size: 5px
  position-picker-chosen:
    backgroundColor: "{colors.primary}"
    rounded: "{rounded.thumbnail}"
    width: 34px
    height: 10px
  rule:
    backgroundColor: "{colors.border}"
    height: 1px
  problem:
    textColor: "{colors.danger}"
    typography: "{typography.notice}"
  tooltip:
    backgroundColor: "{colors.inverse}"
    textColor: "{colors.inverse-text}"
---

# Studio

How Instamark looks, for people and coding agents who change its interface or make something in its look. It is in the [DESIGN.md format](https://github.com/google-labs-code/design.md).

The code is the source of truth: `@internal/app/theme.go` for the theme and the main button, and `@internal/app/view.go` for the styles that several elements share. Where this file and the code differ, the code is right and this file needs correcting. Change both together.

Sizes in the code are in DIPs, the system's scaled pixels. The format has no such unit, so `px` here means DIPs.

## Overview

Instamark is a dark room for looking at a video. The window is dark whatever the system's setting, so that the video is the brightest thing in it. The video lies on a stage that is darker than the rest, in a glow of its own colors, and the controls stay in a quiet panel beside it.

Amber is the only accent. It marks what to do next and what is chosen, and nothing else competes with it. The grays are nearly neutral, and the text is a warm white rather than a pure one.

The app is for repeated use: what is needed every time is in sight, and what seldom changes is folded away with a line saying what is chosen in it.

## Colors

In the code these are fields of `theme`, or `s.Palette` in a style. Use those rather than hex values.

| Token | In the code | For |
| :-- | :-- | :-- |
| `primary` | `Accent` | Primary buttons, links, the filled part of sliders and progress bars, the chosen place, the part of a video to keep, the border of a focused field, and hints on what is missing |
| `primary-hover`, `primary-pressed` | `AccentHover`, `AccentPressed` | Primary buttons other than the main one |
| `on-primary` | `AccentText` | Text and marks on amber |
| `stage` | `stageColor` | Around the video, the empty and opening screens, and the window before it is drawn |
| `drop-area` | `#141417` in `view.go` | The area to drop videos on, a little lighter than the stage |
| `background` | `Background` | The side panel and the popup of fonts |
| `surface`, `surface-hover`, `surface-pressed` | `Surface`, `SurfaceHover`, `SurfacePressed` | Buttons, fields and the position picker. `surface-pressed` is also behind the chosen row, font and segment, and behind a thumbnail until it is read |
| `border` | `Border` | Outlines, the rules between groups, the line beside the panel and the track of sliders |
| `border-strong` | `BorderStrong` | Check boxes, hovered fields and the places that are not chosen |
| `text`, `text-muted` | `Text`, `TextMuted` | Text, and what is secondary: names of controls, summaries, details and arrows |
| `inverse`, `inverse-text` | `Inverse`, `InverseText` | Tooltips and messages such as the one with Undo |
| `focus`, `selection` | `Focus`, `Selection` | The ring around what has the keyboard's focus, and selected text |
| `heart` | `#e0314b` in `credit.go` | The heart in the credit line only |
| `preview-backdrop` | `0x3a, 0x38, 0x40` in `view.go` | Behind the watermark shown on the empty screen, as if on a video |

These are not set by the app, and come from `ui.DarkTheme()` of the MyGo version in `go.mod`, v1.0.0-beta.15. Check them when updating MyGo.

| Token | In the code | For |
| :-- | :-- | :-- |
| `danger` | `Danger` | What went wrong, and deleting |
| `success` | `Success` | "Saved" on a row of the list |
| `warning` | `Warning` | Not used by the app so far. It is close to the accent, so do not rely on the color alone |
| `inactive-accent` | `InactiveAccent` | The accent of MyGo's own controls while the window is not active |
| `scrollbar` | `Scrollbar` | The thumbs of scroll bars |

## Typography

Headings are in Montserrat at weight 600, through `heading(size)` in `theme.go`. Everything else is in the system's own interface font, so that the controls feel at home on macOS and Windows.

- **`heading-lg`:** "Drop videos here" on the empty screen, and "Instamark needs ffmpeg".
- **`heading-md`:** the title once the videos are saved.
- **`heading-sm`:** the groups of the panel: Watermark, Placement and Export. Also the app's name in the title bar, muted, as the one use of Montserrat that is not a heading.
- **`body`, `body-mac`:** text without a size of its own. MyGo makes it 14 on Windows and 13 on macOS, so leave the size out. The `Style` fold's title is 13 on both.
- **`button-main`:** the main button, semibold and in the body's size.
- **`notice`:** problems, in `danger`.
- **`small`:** names of controls, summaries, details, links and compact buttons. In the shared style `small` it is also muted.
- **`font-choice`:** each name in the popup of fonts, in the font it names.

The other fonts in `internal/watermark/fonts/` are for watermarks. In the interface they show only in the font picker and in the watermark itself.

## Layout

The window opens at 940 × 780 and goes down to 720 × 600. The stage takes the width that the panel leaves, and a line of 1 separates the two. The title bar is part of the window: each column starts with `titleBar`, 44 high, or 20 for the panel's on macOS, where the window's own buttons are not over it. Over the stage it has the icon at 22 and the app's name at the left, clear of the buttons on macOS, and the video's name in the middle. A long one is cut off before the app's name.

- **Stage:** `stage-side` on its left and right, 16 below, `stage-gap` between its parts. On the empty screen, and the one asking for ffmpeg, the gap is 14. The video grows into the room left.
- **Panel:** `panel-width` wide, with `panel-side` on its left and right. Groups are `section` apart with a rule between them, and the controls in one are `group` apart. In a low window the controls scroll, and the main button stays in view.
- **Rows of controls:** `row` between the parts. Names of controls are `label-width` wide, so that the controls line up. Sliders are in rows of 26.
- **Smaller gaps:** `lines` between a name and the line under it, `tight` in the timeline, the credit line and beside a row's ✕, `close` in the list.
- **`footer`:** between a problem and the main button, and above them.

MyGo's own unit is 4, but the values here do not all follow it. Take one of these before adding another.

## Elevation & Depth

Depth comes from shades of gray: the stage is the darkest, then the drop area, the background, and the surfaces, which get lighter when hovered and pressed. Outlines are 1 wide. Only these have a shadow or a glow:

- **The video:** a glow made of its own frame, small, blurred and at 85%, and a shadow 6 down, blurred by 20, in black at 35%.
- **The main button:** a line of light inside its top edge, 1 down in white at 35%, and an amber glow 4 down, blurred by 16, in `rgba(245, 168, 59, 0.18)`.
- **The popup of fonts:** a shadow 6 down, blurred by 20, in black at 16%.

Menus, tooltips and messages keep the shadows MyGo gives them.

## Shapes

Corners are rounder the larger or more important a thing is. `control` is the theme's `Radius`, which MyGo's own controls follow, so it needs no setting on them.

- **`thumbnail`:** thumbnails in the list and the mark of the chosen place.
- **`menu-item`:** the choices in the popup of fonts, inside its `control` corners.
- **`fold`:** the headers that fold.
- **`control`:** buttons, fields, popups, and the preview of the next watermark.
- **`button-main`:** the main button.
- **`video`:** the video, and the position picker as a small picture of it. It is `corner` in the code.
- **`drop-area`:** the drop area.

Small marks are round, with half their size as the radius: the tick at 26 and the places not chosen at 5, which have 13 and 3.

## Motion & Micro-interaction

Things move when they change, so that the change can be followed. Nothing moves for decoration, and nothing loops but a progress bar while the length of the work is unknown. The motion is by springs, for which the format has no tokens. Use MyGo's by name and do not replace them with curves:

- **`ui.Snappy`** (period of 500 ms, bounce of 0.15) for nearly everything: rows joining, leaving and moving in the list, the mark of the chosen place, the arrow of a fold, the drop area and the main button.
- **`ui.Bouncy`** (period of 500 ms, bounce of 0.3) for the tick of a finished export only, which grows from 30%. It is the one moment to celebrate.

Opening videos fades the editor in over the empty screen, in 450 ms on an ease-in-out curve, as a fade has nothing to spring. The empty screen stays under it until then, so that the logo does not blink. "Opening video…" shows only when that takes longer than 250 ms.

A row comes in from 8 below while it fades in, and only fades as it leaves. The drop area grows to 100.8% under dragged files, and the main button shrinks to 98.5% while pressed. These springs follow the system's setting for less motion by themselves.

## Components

- **Main button:** `primary` in `theme.go`, on a `ui.PrimaryButton`. There is one on a screen, for the next step: "Download ffmpeg", "Choose Videos…", "Add Watermark" or "Show in Folder". Its fill is a gradient from top to bottom, `#ffbd5c` to `#ee9a27`, and `#ffcb7d` to `#f8a838` when hovered. Pressed, it shrinks. The format has no gradients, so its tokens leave the fill out.
- **Primary button:** `ui.PrimaryButton` as it is, flat amber, for confirming something small, as the name of a saved watermark.
- **Button:** `ui.Button` as it is, with a `border` outline. Compact ones are 26 high with `small` text, and those under the main button of the finished screen are 34.
- **Quiet button:** `quiet` in `view.go`, for what is there but seldom needed, as Clear, Reset and ✕. It has neither fill nor outline until it is hovered. With only ✕ it is 28 wide.
- **Side panel:** `panel` in `view.go`. Its groups are Watermark, Placement and Export. What seldom changes goes in a `fold`, which shows a muted summary while closed.
- **Row of the list:** 48 high in all, with a button 44 high for the video and ✕ beside it. The button is quiet, with 6 on its sides and 10 between a thumbnail, the name over its details, and its state. The video in the preview has `surface-pressed` behind it. Its state is muted, `success` when saved and `danger` when it failed, always with a word. The list shows 3.4 rows, so that a part of one tells that there are more.
- **Position picker:** a small picture of the video with nine places. Each is a dot, and the chosen one is a wide amber mark, as a watermark would be. Each has a name for tooltips and screen readers. It is hidden while the watermark repeats.
- **Drop area:** outlined in `border`, and in `primary` while files are over it. "Add Videos" above the credit line is outlined too, with dashes, to say that it takes files.
- **Rule:** `rule()` in `stage.go`, between the groups of the panel.
- **Problem:** `problemText`, over the main button or in the drop area, saying what went wrong in a sentence.

## Do's and Don'ts

- Do keep the video the brightest and most colorful thing in the window.
- Do keep the app dark when the system is light.
- Do use amber for the next step and for what is chosen. Don't use it for decoration, and don't add a second accent.
- Do have one main button on a screen at most.
- Do take colors from `s.Palette`, and reuse `small`, `quiet`, `danger`, `heading` and `primary` before writing a new style.
- Do give every control a label for screen readers, and keep the focus ring.
- Do pair `danger` and `success` with words.
- Don't set interface text in a watermark font other than Montserrat, nor use Montserrat for anything but headings and the app's name.
- Don't put panels, cards or shadows on the stage. It holds the video, the timeline, the list and the credit line.
- Don't add another control to the panel in plain sight if it is seldom changed. Put it in a fold, and in the fold's summary.
- Don't animate what the user did not change.
