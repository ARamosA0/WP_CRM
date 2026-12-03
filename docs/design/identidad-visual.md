# Identidad visual

Hecha con el skill `frontend-design` (diseño §8.7) en la Fase 0. Los tokens viven en `frontend/app/src/styles/theme.css` y los pares de contraste en `frontend/app/src/styles/contrast.ts`, que una prueba verifica.

## Brief

- **Para quién:** dueños de bodegas, zapaterías y sastrerías de barrio en Perú. Muchos no son jóvenes y atienden de pie, con el celular en la mano y a veces al sol.
- **Dónde:** todo el día en el celular. También en una PC del negocio.
- **Para qué:** contestar, dar seguimiento y mover ventas. Es una herramienta de trabajo, no una vitrina.
- **Cómo se siente:** cercana y del barrio, no "SaaS genérico".

## Concepto: el letrero del barrio

Las tiendas de barrio se reconocen por su **letrero pintado a mano**: un fondo de color fuerte con letras gruesas, legible desde la vereda. Ese letrero es lo único audaz de la app. Todo lo demás es tranquilo, claro y de alto contraste, como una buena libreta de apuntes.

- **El letrero** es la franja amarilla con letras añil de cada sección (`HOY`, `CHATS`…) y la marca. Es lo memorable.
- **Lo demás** es papel claro, tinta oscura y un solo color de acción (añil). Las urgencias usan rosa chicha, tomado de los afiches chicha, y solo allí.

## Nombre (provisional)

**Casero.** En Perú el vendedor le dice "casero" o "casera" a su cliente de siempre, y eso es lo que la app ayuda a cuidar. Es una **propuesta**: el nombre lo decide el dueño del producto. Cambia en tres lugares: el `manifest` de la PWA (`vite.config.ts`), `index.html` y la marca del menú.

## Paleta

| Nombre | Hex | Uso |
|---|---|---|
| Tinta | `#1B1E33` | Texto principal. Un azul muy oscuro, no negro puro. |
| Añil | `#26306E` | Acción principal (botones, enlaces, ítem activo) y letras del letrero. El añil es el azul de los balcones limeños y de la tiza de sastre. |
| Amarillo letrero | `#FFC629` | Fondo del letrero y marca del ítem activo. Nunca lleva texto que no sea añil o tinta. |
| Papel | `#F2F3F7` | Fondo de la app. Un gris azulado frío: no es crema. |
| Blanco | `#FFFFFF` | Hojas: formularios, listas, menú. |
| Gris | `#565B70` | Texto secundario y etiquetas de navegación inactivas. |
| Rosa chicha | `#BF1E62` | Solo urgencias ("Contestar ya", contadores de sin responder). |
| Rojo | `#B42318` | Errores de formularios. |
| Verde | `#1E7148` | Confirmaciones y ventas ganadas. |
| Borde | `#7C8299` | Borde de campos y controles (3:1 o más, WCAG 1.4.11). |
| Añil suave | `#E6E8F4` | Fondo del ítem activo del menú lateral y de avisos informativos. |

### Pares de contraste (WCAG 2.x, AA ≥ 4,5)

| Texto | Fondo | Contraste |
|---|---|---|
| Tinta | Blanco | 16,40 |
| Tinta | Papel | 14,79 |
| Añil | Blanco | 12,14 |
| Añil | Papel | 10,95 |
| Blanco | Añil | 12,14 |
| Añil | Amarillo | 7,72 |
| Tinta | Amarillo | 10,44 |
| Gris | Blanco | 6,72 |
| Gris | Papel | 6,06 |
| Añil | Añil suave | 9,95 |
| Gris | Añil suave | 5,51 |
| Rosa chicha | Blanco | 5,87 |
| Blanco | Rosa chicha | 5,87 |
| Rojo | Blanco | 6,57 |
| Rojo | Papel | 5,93 |
| Verde | Blanco | 5,98 |
| Blanco | Verde | 5,98 |

`contrast.test.ts` recorre estos pares; si alguien cambia un color y baja de 4,5, la prueba falla.

## Tipografía

- **Atkinson Hyperlegible Next** para todo el texto. La diseñó el Braille Institute para personas con baja visión: distingue `I`, `l` y `1`, y `O` y `0`, y se lee bien en pantallas chicas y con sol. Es la decisión que más le sirve a este público. Se sirve desde la app (`@fontsource-variable`), así que funciona sin conexión.
- **Bungee** solo en el letrero: la marca y el título de cada sección. Es una tipografía inspirada en los letreros urbanos y se escribe solo en mayúsculas, como los letreros pintados. No se usa en etiquetas, botones ni textos largos.

### Escala

Base de 16 px y razón de 1,2 (tercera menor). El texto nunca baja de 13 px.

| Token | Tamaño | Uso |
|---|---|---|
| `text-sm` | 13 px | Etiquetas de la barra inferior, ayudas |
| `text-base` | 16 px | Texto, campos, botones |
| `text-lg` | 19 px | Saludo, títulos de bloque |
| `text-xl` | 23 px | Título de pantalla en formularios |
| `text-2xl` | 28 px | Letrero en celular |
| `text-3xl` | 33 px | Letrero en PC |

- **Interlineado:** 1,5 en texto y 1,15 en el letrero.
- **Pesos:** 400 en texto, 700 en botones, saludo y títulos. No se usan cursivas ni texto en mayúsculas fuera del letrero.

## Forma

- **Radios:** cada nivel tiene el suyo.
  - Letrero: 4 px, como una tabla pintada.
  - Campos y botones: 10 px.
  - Hojas (formularios, listas): 16 px.
  - Ítem activo del menú lateral: 999 px.
- **Sombras:** ninguna. Las hojas se separan del papel por el color.
- **Toques:** 44 × 44 px como mínimo en todo lo que se toca.
- **Foco:** anillo de 3 px en añil con 2 px de separación, visible con teclado.
- **Movimiento:** solo como respuesta a una acción (abrir, confirmar). Se respeta `prefers-reduced-motion`.

## Distribución

Alineado a la izquierda. Una sola columna de lectura, de 40 rem como máximo.

**Celular y tablet (< 1024 px):** el letrero arriba, el contenido y la barra inferior fija.

```
┌───────────────────────────┐
│▓▓ HOY ▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓│  ← letrero: amarillo, Bungee añil
│ Hola, Lupita              │
│ Zapatería Lupita          │
│                           │
│  (contenido)              │
│                           │
├───────────────────────────┤
│ ▔▔▔▔                      │  ← pestaña amarilla sobre el ítem activo
│ Hoy  Chats Clientes  Más  │  ← ícono + texto, 64 px de alto
└───────────────────────────┘
```

**PC (≥ 1024 px):** menú lateral de 256 px con la marca arriba. El letrero queda sobre el contenido.

```
┌──────────┬──────────────────────────────────┐
│▓ CASERO ▓│▓▓ HOY ▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓│
│          │ Hola, Lupita                     │
│ ● Hoy    │ Zapatería Lupita                 │
│   Chats  │                                  │
│ Clientes │  (contenido, ≤ 40 rem)           │
│   Más    │                                  │
└──────────┴──────────────────────────────────┘
```

- **Navegación:** un solo `<nav aria-label="Principal">` con los mismos enlaces en los dos tamaños; solo cambia el CSS (`lg:`).
- **Formularios de ingreso y registro:** una hoja blanca centrada en el papel, con el letrero de la marca arriba.

## Voz

- Se habla de tú, en español de Perú y con palabras del mostrador: "Contestar ya", "Dar seguimiento", "Crear cuenta gratis".
- Un botón dice lo que hace. El mensaje que sigue repite el mismo verbo.
- Los errores dicen qué pasó y qué hacer, sin disculpas: "Revisa tu correo."
- Una pantalla vacía invita a actuar o explica qué aparecerá: "Cuando conectes tu WhatsApp, tus conversaciones aparecerán aquí."

## Principios

1. **Se lee al sol.** El contraste mínimo es AA, el texto base mide 16 px y los toques 44 px.
2. **Un solo letrero.** La audacia está en el encabezado pintado. El resto calla.
3. **Acción primero.** Cada pendiente tiene su botón. El color de acción es uno solo.
4. **Urgencia con un color.** El rosa chicha marca solo lo que no puede esperar.

## Descartado

- **Verde tipo WhatsApp como color de marca:** los bocetos lo usaban, pero se confundiría con la marca de Meta, que la revisión de la app prohíbe (diseño §6.2), y no distingue al producto.
- **Fondo negro con fluorescentes chicha:** es la estética chicha literal y un lugar común de "oscuro con un acento ácido". Cansa la vista todo el día y se lee mal al sol. De lo chicha queda un solo color, para la urgencia.
- **Crema, serif y terracota:** se ve "artesanal", pero es el aspecto genérico de hoy y no dice nada de una bodega.
- **Tarjetas redondeadas idénticas con sombra:** es el kit SaaS. Aquí cada nivel tiene su radio y no hay sombras.
- **Una tipografía de letrero para todo:** Bungee en párrafos o etiquetas cansa y se lee peor. Queda solo en el letrero.
- **Íconos de una librería:** cuatro íconos propios, de trazo simple, bastan para la navegación y evitan una dependencia.
