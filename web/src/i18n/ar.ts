import en from './en'

// Arabic (RTL). An override on the English bundle: keys without a translation
// fall through to `en` (the i18n fallbackLocale), so a partial locale stays safe.
const ar = {
  ...en,
  nav: { ...en.nav, models: 'النماذج', keys: 'المفاتيح', agents: 'الوكلاء', analytics: 'التحليلات', logs: 'السجلات', catalog: 'مصادر الكتالوج', profiles: 'المجموعات', settings: 'الإعدادات', signals: 'الإشارات', language: 'اللغة', theme: 'المظهر', signOut: 'تسجيل الخروج' },
  theme: { light: 'فاتح', dark: 'داكن', system: 'النظام', setLight: 'فاتح', setDark: 'داكن', setSystem: 'اتبع النظام' },
  palette: { ph: 'انتقال إلى صفحة أو تنفيذ إجراء…', empty: 'لا توجد نتائج.', move: 'تنقّل', go: 'افتح', close: 'أغلق' },
  common: { ...en.common, signIn: 'تسجيل الدخول', signOut: 'تسجيل الخروج', refresh: 'تحديث', signInHint: 'سجّل الدخول لإدارة البوابة.', signingIn: 'جارٍ الدخول…', notFound: 'هذه الصفحة غير موجودة.', backHome: 'العودة إلى لوحة التحكم' },
  auth: { ...en.auth, signIn: 'تسجيل الدخول', createAccount: 'إنشاء حساب', email: 'البريد', password: 'كلمة المرور', forgot: 'نسيت كلمة المرور؟', submit: 'تسجيل الدخول', creating: 'جارٍ الإنشاء…', signingIn: 'جارٍ الدخول…', required: 'مطلوب', emailInvalid: 'بريد غير صالح' },
  logs: { ...en.logs, title: 'السجلات', tabServer: 'الخادم', tabRequests: 'الطلبات', searchPh: 'تصفية سجلات الخادم…', serverEmpty: 'لا توجد أسطر بعد.', total: 'المجموع', tokens: 'رموز', colWhen: 'متى', colPlatform: 'المنصة', colModel: 'النموذج', colStatus: 'الحالة', colIn: 'دخول', colOut: 'خروج', colMs: 'مللي', colDetail: 'تفاصيل', empty: 'لا طلبات بعد.', range24h: '24 ساعة', range7d: '7 أيام', range30d: '30 يومًا', range90d: '90 يومًا', rangeAll: 'الكل', byStatus: 'حسب الحالة', byKey: 'حسب المفتاح' },
  analytics: { ...en.analytics, title: 'التحليلات', requests: 'طلبات', success: 'ناجحة', failed: 'فاشلة', tokens: 'رموز', successRate: 'معدل النجاح', daily: 'الحجم اليومي', byPlatform: 'حسب المنصة', topModels: 'أفضل النماذج', noData: 'لا بيانات في المدى.', colPlatform: 'المنصة', colModel: 'النموذج', colTokens: 'رموز', colAvg: 'متوسط' },
  keys: { ...en.keys, title: 'مفاتيح API', addKey: 'إضافة مفتاح', checkAll: 'فحص الكل', checking: 'جارٍ الفحص…', search: 'بحث…', loading: 'جارٍ التحميل…', show: 'إظهار', hide: 'إخفاء', copy: 'نسخ', save: 'حفظ', cancel: 'إلغاء', delete: 'حذف', confirmDelete: 'حذف هذا المفتاح؟', saved: 'تم الحفظ.' },
  settings: { ...en.settings, title: 'الإعدادات', applied: 'تم الحفظ.', reveal: 'إظهار', hide: 'إخفاء' },
}
export default ar