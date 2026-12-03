// The app's sections, in navigation order. The same links serve the bottom
// bar (phone, tablet) and the side menu (PC).
export const NAV_ITEMS = [
  { to: '/hoy', label: 'Hoy', icon: 'hoy' },
  { to: '/chats', label: 'Chats', icon: 'chats' },
  { to: '/clientes', label: 'Clientes', icon: 'clientes' },
  { to: '/mas', label: 'Más', icon: 'mas' },
] as const

export type NavIcon = (typeof NAV_ITEMS)[number]['icon']
