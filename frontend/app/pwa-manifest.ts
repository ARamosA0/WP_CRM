import type { ManifestOptions } from 'vite-plugin-pwa'

// The web app manifest. "Casero" is a provisional name (see
// docs/design/identidad-visual.md); the colors are the palette's amarillo
// (letrero) and papel.
export const manifest: Partial<ManifestOptions> = {
  name: 'Casero',
  short_name: 'Casero',
  description: 'Contesta, da seguimiento y vende a tus clientes de WhatsApp.',
  lang: 'es-PE',
  display: 'standalone',
  start_url: '/hoy',
  scope: '/',
  theme_color: '#FFC629',
  background_color: '#F2F3F7',
  icons: [
    { src: '/icon-192.png', sizes: '192x192', type: 'image/png', purpose: 'any' },
    { src: '/icon-512.png', sizes: '512x512', type: 'image/png', purpose: 'any' },
    { src: '/icon-512-maskable.png', sizes: '512x512', type: 'image/png', purpose: 'maskable' },
  ],
}
