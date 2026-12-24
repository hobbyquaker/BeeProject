# Branding

The BeeProject bee: a comic bee with a clipboard, whose stinger is a pencil tip.

- `src/mark.svg`: the mark. `src/favicon.svg`: the simplified cut for small sizes.
- `build.mjs`: writes every branding file in `web/static/`; never edit those by hand.
- `preview.html`: everything at real size on light and dark.
- `tools/zoom.mjs <out.png> <svg>...`: 16, 32 and 48 px renders, enlarged pixel by pixel.

Build: `npm install && npx playwright install --only-shell chromium && npm run build`. It also renders the
preview page to `out/` (not committed).

The lettering is Baloo 2 (SIL Open Font License), converted to outlines. Palette: ink `#2B1B12`, honey `#FFB61E`, cream `#FFF7E3`.
