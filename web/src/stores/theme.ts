import { ref, watch } from 'vue'

// Theme is one of three persisted modes. 'system' follows the OS color scheme;
// the other two pin it. The value lands on document.documentElement.dataset.theme,
// which theme.css binds the whole palette to.
export type Theme = 'light' | 'dark' | 'system'
const KEY = 'gofreellmapi.theme'

function read(): Theme {
	if (typeof localStorage === 'undefined') return 'system'
	const v = localStorage.getItem(KEY)
	return v === 'light' || v === 'dark' || v === 'system' ? (v as Theme) : 'system'
}
function apply(theme: Theme) {
	if (typeof document === 'undefined') return
	const mql = matchMedia('(prefers-color-scheme: dark)')
	const resolve = () => {
		const eff = theme === 'system' ? (mql.matches ? 'dark' : 'light') : theme
		document.documentElement.dataset.theme = eff
	}
	resolve()
	if (theme === 'system') mql.addEventListener('change', resolve)
}

export const theme = ref<Theme>(read())
let mql: MediaQueryList | undefined
// apply once at import so the persisted choice is honored before the first paint.
apply(theme.value)
export function setTheme(next: Theme) { theme.value = next; if (typeof localStorage !== 'undefined') localStorage.setItem(KEY, next); apply(next) }
export function toggleTheme() { const m: Record<Theme, Theme> = { light: 'dark', dark: 'light', system: 'light' }; setTheme(m[theme.value]) }