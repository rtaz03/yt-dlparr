// Writes the page's icons and link-preview image into web/public/ (run by
// scripts/icons.sh). The mark is a red download arrow over a light tray in a
// near-black rounded square; every file comes from the SVG strings below, and
// Playwright's Chromium renders the PNGs. The outputs are committed: run this
// again only when the mark or the preview changes.

import { mkdir, readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { chromium, type Page } from "@playwright/test";

const web = path.resolve(import.meta.dirname, "..");
const out = path.join(web, "public");

const page = "#0f0f0f";
const red = "#ff0000";
const light = "#f5f5f5";
const edge = "#4d4d4d";

const description =
  "Download videos and audio with yt-dlp from your browser. Self-hosted.";

const glyph = `<path d="M16 6.5v12M10 12.5l6 6 6-6" fill="none" stroke="${red}" stroke-width="3.5" stroke-linecap="round" stroke-linejoin="round"/><path d="M9.5 25h13" stroke="${light}" stroke-width="3" stroke-linecap="round"/>`;

// The tab icon: a rounded square whose grey edge keeps it apart from a dark
// tab strip.
const faviconSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><title>yt-dlparr</title><rect x="1.5" y="1.5" width="29" height="29" rx="7" fill="${page}" stroke="${edge}"/>${glyph}</svg>\n`;

// Full-bleed square for platforms that round or mask the corners themselves
// (apple-touch-icon, the maskable icon). scale shrinks the glyph about the
// centre: the maskable icon keeps it inside the middle 80% safe zone.
function squareSVG(scale: number): string {
  const offset = 16 * (1 - scale);
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32"><rect width="32" height="32" fill="${page}"/><g transform="translate(${offset} ${offset}) scale(${scale})">${glyph}</g></svg>`;
}

async function png(p: Page, svg: string, size: number): Promise<Buffer> {
  await p.setViewportSize({ width: size, height: size });
  await p.setContent(
    `<style>html,body{margin:0;background:transparent}</style><img width="${size}" height="${size}" src="data:image/svg+xml;base64,${Buffer.from(svg).toString("base64")}">`,
  );
  await p
    .locator("img")
    .evaluate((img: { decode(): Promise<void> }) => img.decode());
  return p.screenshot({ omitBackground: true });
}

// An ICO whose entries are PNGs (valid since Windows Vista).
function ico(images: { size: number; data: Buffer }[]): Buffer {
  const header = Buffer.alloc(6);
  header.writeUInt16LE(1, 2);
  header.writeUInt16LE(images.length, 4);
  const entries: Buffer[] = [];
  let offset = 6 + 16 * images.length;
  for (const { size, data } of images) {
    const e = Buffer.alloc(16);
    e.writeUInt8(size % 256, 0);
    e.writeUInt8(size % 256, 1);
    e.writeUInt16LE(1, 4);
    e.writeUInt16LE(32, 6);
    e.writeUInt32LE(data.length, 8);
    e.writeUInt32LE(offset, 12);
    entries.push(e);
    offset += data.length;
  }
  return Buffer.concat([header, ...entries, ...images.map((i) => i.data)]);
}

async function ogImage(p: Page): Promise<Buffer> {
  const font = await readFile(
    path.join(
      web,
      "node_modules/@fontsource-variable/geist/files/geist-latin-wght-normal.woff2",
    ),
  );
  await p.setViewportSize({ width: 1200, height: 630 });
  await p.setContent(`<style>
@font-face{font-family:Geist;font-weight:100 900;src:url(data:font/woff2;base64,${font.toString("base64")}) format("woff2")}
html,body{margin:0;width:1200px;height:630px}
body{display:flex;flex-direction:column;align-items:center;justify-content:center;gap:36px;font-family:Geist;color:#fafafa;
background:radial-gradient(ellipse 55% 60% at 50% 50%,color-mix(in srgb,${red} 36%,transparent),color-mix(in srgb,${red} 12%,transparent) 45%,transparent 72%),${page}}
.row{display:flex;align-items:center;gap:40px}
h1{margin:0;font-size:120px;font-weight:650;letter-spacing:-0.03em}
p{margin:0;font-size:31px;white-space:nowrap;color:#d4d4d4}
</style><div class="row"><img width="160" height="160" src="data:image/svg+xml;base64,${Buffer.from(faviconSVG).toString("base64")}"><h1>yt-dlparr</h1></div><p>${description}</p>`);
  await p.evaluate("document.fonts.ready.then(() => undefined)");
  await p
    .locator("img")
    .evaluate((img: { decode(): Promise<void> }) => img.decode());
  return p.screenshot();
}

async function main() {
  await mkdir(out, { recursive: true });
  const browser = await chromium.launch();
  try {
    const p = await browser.newPage({ colorScheme: "light" });
    const write = (name: string, data: Buffer | string) =>
      writeFile(path.join(out, name), data);

    await write("favicon.svg", faviconSVG);
    const sizes = [16, 32, 48];
    const small = [];
    for (const size of sizes) {
      small.push({ size, data: await png(p, faviconSVG, size) });
    }
    await write("favicon.ico", ico(small));
    await write("apple-touch-icon.png", await png(p, squareSVG(0.8), 180));
    await write("icon-192.png", await png(p, faviconSVG, 192));
    await write("icon-512.png", await png(p, faviconSVG, 512));
    await write("icon-maskable-512.png", await png(p, squareSVG(0.75), 512));
    await write("og-image.png", await ogImage(p));
  } finally {
    await browser.close();
  }
}

await main();
