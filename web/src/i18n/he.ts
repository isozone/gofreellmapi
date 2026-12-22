import en from './en'

// Hebrew (RTL). Built as an override on the English bundle rather than a full
// copy: keys that have no translation fall through to `en`, which is also the
// i18n fallbackLocale, so a partial locale is always safe. Only the strings an
// operator reads most are translated here.
const he = {
  ...en,
  nav: { ...en.nav, models: 'מודלים', keys: 'מפתחות', agents: 'סוכנים', analytics: 'אנליטיקה', logs: 'יומנים', catalog: 'מקורות קטלוג', profiles: 'קבוצות', settings: 'הגדרות', signals: 'אותות', language: 'שפה', theme: 'ערכת נושא', signOut: 'התנתקות' },
  theme: { light: 'בהיר', dark: 'כהה', system: 'מערכת', setLight: 'עבור לבהיר', setDark: 'עבור לכהה', setSystem: 'עקוב אחר המערכת' },
  palette: { ph: 'מעבר למסך או הפעלת פעולה…', empty: 'אין תוצאות.', move: 'ניווט', go: 'פתח', close: 'סגור' },
  common: { ...en.common, signIn: 'התחברות', signOut: 'התנתקות', refresh: 'רענון', signInHint: 'התחברו כדי לנהל את השער.', signingIn: 'מתחבר…', notFound: 'העמוד אינו קיים.', backHome: 'חזרה ללוח הבקרה' },
  auth: { ...en.auth, signIn: 'התחברות', createAccount: 'יצירת חשבון', email: 'דואר אלקטרוני', password: 'סיסמה', forgot: 'שכחת סיסמה?', submit: 'התחברות', creating: 'יוצר…', signingIn: 'מתחבר…', required: 'שדה חובה', emailInvalid: 'כתובת דואר לא תקינה' },
  logs: { ...en.logs, title: 'יומנים', tabServer: 'שרת', tabRequests: 'בקשות', searchPh: 'סינון יומני השרת…', serverEmpty: 'אין שורות יומן עדיין.', total: 'סה״כ', tokens: 'אסימונים', colWhen: 'מתי', colPlatform: 'פלטפורמה', colModel: 'מודל', colStatus: 'מצב', colIn: 'קלט', colOut: 'פלט', colMs: 'מ״ש', colDetail: 'פירוט', empty: 'אין בקשות עדיין.', range24h: '24 ש׳', range7d: '7 ימים', range30d: '30 יום', range90d: '90 יום', rangeAll: 'הכל', byStatus: 'לפי מצב', byKey: 'לפי מפתח' },
  analytics: { ...en.analytics, title: 'אנליטיקה', requests: 'בקשות', success: 'הצלחה', failed: 'כשלון', tokens: 'אסימונים', successRate: 'שיעור הצלחה', daily: 'נפח יומי', byPlatform: 'לפי פלטפורמה', topModels: 'מודלים מובילים', noData: 'אין נתונים בטווח.', colPlatform: 'פלטפורמה', colModel: 'מודל', colTokens: 'אסימונים', colAvg: 'ממוצע' },
  keys: { ...en.keys, title: 'מפתחות API', addKey: 'הוספת מפתח', checkAll: 'בדיקת הכול', checking: 'בודק…', search: 'חיפוש…', loading: 'טוען…', show: 'הצג', hide: 'הסתר', copy: 'העתקה', save: 'שמירה', cancel: 'ביטול', delete: 'מחיקה', confirmDelete: 'למחוק את המפתח?', saved: 'נשמר.' },
  settings: { ...en.settings, title: 'הגדרות', applied: 'נשמר.', reveal: 'הצג', hide: 'הסתר' },
}
export default he