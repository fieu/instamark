// Makes card.png, the repo's social preview. The README says how.
import { readFile, writeFile } from 'node:fs/promises'
import satori from 'satori'
import sharp from 'sharp'

const here = file => new URL(file, import.meta.url)
// Satori draws internal/watermark/fonts/Montserrat.ttf at its thinnest, as it is a variable font.
const font = async weight => ({
  name: 'Montserrat', weight,
  data: await readFile(here(`node_modules/@fontsource/montserrat/files/montserrat-latin-${weight}-normal.woff`)),
})
const svgURL = text => `data:image/svg+xml;base64,${Buffer.from(text).toString('base64')}`
const box = (style, ...children) => ({ type: 'div', props: { style: { display: 'flex', ...style }, children } })
const image = (src, width, height) => ({ type: 'img', props: { src, width, height } })

// The icon without the empty room around it.
const icon = (await readFile(here('../../icons/app.svg'), 'utf8')).replace('viewBox="0 0 1024 1024"', 'viewBox="100 100 824 824"')

const scene = `<svg xmlns="http://www.w3.org/2000/svg" width="560" height="350" viewBox="0 0 560 350">
  <defs><linearGradient id="sky" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#3d458c"/><stop offset=".75" stop-color="#ff9a62"/></linearGradient></defs>
  <rect width="560" height="350" fill="url(#sky)"/>
  <circle cx="436" cy="112" r="36" fill="#ffe2a8"/>
  <path d="M0 176C110 140 190 176 300 208S470 226 560 186V350H0Z" fill="#825478"/>
  <path d="M0 252C90 230 150 190 240 196S420 268 560 226V350H0Z" fill="#46345c"/>
  <path d="M0 268C80 310 150 292 230 268S420 284 560 262V350H0Z" fill="#181c34"/>
  <circle cx="280" cy="175" r="46" fill="#0c0c0e" fill-opacity=".6"/>
  <path d="M268 155V195L300 175Z" fill="#f3f1ed" stroke="#f3f1ed" stroke-width="6" stroke-linejoin="round"/>
</svg>`

const card = box(
  { width: 1280, height: 640, boxSizing: 'border-box', padding: 80, alignItems: 'center', justifyContent: 'space-between', color: '#f3f1ed', fontFamily: 'Montserrat', backgroundImage: 'linear-gradient(135deg, #17171a, #0c0c0e)' },
  box({ flexDirection: 'column', width: 520 },
    image(svgURL(icon), 112, 112),
    box({ marginTop: 28, fontSize: 80, fontWeight: 600, letterSpacing: -2 }, 'Instamark'),
    box({ marginTop: 12, fontSize: 36, fontWeight: 500, lineHeight: 1.3 }, 'Add a text or image watermark to your videos'),
    box({ marginTop: 28, fontSize: 28, fontWeight: 600, color: '#f5a83b' }, 'macOS and Windows')),
  box({ position: 'relative', width: 560, height: 350, borderRadius: 24, overflow: 'hidden' },
    image(svgURL(scene), 560, 350),
    box({ position: 'absolute', right: 28, bottom: 22, fontSize: 40, fontWeight: 600, textShadow: '0 2px 8px rgba(0,0,0,0.5)' }, '@yourname')),
)

const drawing = await satori(card, { width: 1280, height: 640, fonts: await Promise.all([500, 600].map(font)) })
await writeFile(here('card.png'), await sharp(Buffer.from(drawing)).flatten().png().toBuffer())
