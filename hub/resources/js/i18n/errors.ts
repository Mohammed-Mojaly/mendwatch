import type { Locale } from '@/types';

// The server writes validation messages in English. In Arabic, known messages
// are matched against these templates and rewritten; anything unknown is shown as is.

type Template = [english: string, arabic: string];

const templates: Template[] = [
    ['The :attribute field is required.', 'حقل :attribute مطلوب.'],
    ['The :attribute field must be a valid email address.', 'حقل :attribute يجب أن يكون بريدًا إلكترونيًا صحيحًا.'],
    ['The :attribute field must be a valid URL.', 'حقل :attribute يجب أن يكون رابطًا صحيحًا.'],
    ['The :attribute field must not be greater than :max characters.', 'حقل :attribute يجب ألا يزيد عن :max حرفًا.'],
    ['The :attribute field must not be greater than :max.', 'حقل :attribute يجب ألا يزيد عن :max.'],
    ['The :attribute field must be at least :min characters.', 'حقل :attribute يجب ألا يقل عن :min أحرف.'],
    ['The :attribute field must be at least :min.', 'حقل :attribute يجب ألا يقل عن :min.'],
    ['The :attribute field must be between :min and :max.', 'حقل :attribute يجب أن يكون بين :min و :max.'],
    ['The :attribute field must be a number.', 'حقل :attribute يجب أن يكون رقمًا.'],
    ['The :attribute field must be an integer.', 'حقل :attribute يجب أن يكون عددًا صحيحًا.'],
    ['The :attribute field must be a string.', 'حقل :attribute يجب أن يكون نصًا.'],
    ['The :attribute field must be an array.', 'حقل :attribute يجب أن يكون قائمة.'],
    ['The :attribute field must be a list.', 'حقل :attribute يجب أن يكون قائمة.'],
    ['The :attribute field format is invalid.', 'صيغة حقل :attribute غير صحيحة.'],
    ['The :attribute field is invalid.', 'قيمة حقل :attribute غير صحيحة.'],
    ['The selected :attribute is invalid.', 'القيمة المختارة في :attribute غير صحيحة.'],
    ['The :attribute field confirmation does not match.', 'تأكيد حقل :attribute غير مطابق.'],
    ['The :attribute field must match :other.', 'حقل :attribute يجب أن يطابق :other.'],
    ['The :attribute has already been taken.', 'قيمة :attribute مستخدمة من قبل.'],
    ['The :attribute field must contain at least one letter.', 'حقل :attribute يجب أن يحتوي على حرف واحد على الأقل.'],
    ['The :attribute field must contain at least one number.', 'حقل :attribute يجب أن يحتوي على رقم واحد على الأقل.'],
    ['The :attribute field must contain at least one symbol.', 'حقل :attribute يجب أن يحتوي على رمز واحد على الأقل.'],
    [
        'The :attribute field must contain at least one uppercase and one lowercase letter.',
        'حقل :attribute يجب أن يحتوي على حرف كبير وحرف صغير على الأقل.',
    ],
    ['The password appeared in a data breach.', 'كلمة المرور هذه ظهرت في تسريب بيانات؛ اختر غيرها.'],
    ['The password is incorrect.', 'كلمة المرور غير صحيحة.'],
    ['The provided password is incorrect.', 'كلمة المرور غير صحيحة.'],
    ['These credentials do not match our records.', 'بيانات الدخول غير صحيحة.'],
    [
        'Too many login attempts. Please try again in :seconds seconds.',
        'محاولات دخول كثيرة. حاول مجددًا بعد :seconds ثانية.',
    ],
    ['Too many login attempts. Please try again later.', 'محاولات دخول كثيرة. حاول لاحقًا.'],
    ['Too many login attempts.', 'محاولات دخول كثيرة.'],

    ['A user with this email already exists.', 'يوجد مستخدم بهذا البريد.'],
    ['A group with this name already exists.', 'توجد مجموعة بهذا الاسم.'],
    ['Choose a group.', 'اختر مجموعة.'],
    ['Choose a server.', 'اختر خادمًا.'],
    ['Choose a service.', 'اختر خدمة.'],
    ['Choose where the rule applies.', 'اختر أين تنطبق القاعدة.'],
    ['Choose what this channel should receive alerts for.', 'اختر ما الذي تستقبل هذه القناة تنبيهاته.'],
    [
        'Send a test message through this channel before routing alerts to it.',
        'أرسل رسالة تجريبية عبر هذه القناة قبل توجيه التنبيهات إليها.',
    ],
    ['Enter the bot token first.', 'أدخل رمز البوت أولًا.'],
    ['The channel type cannot be changed.', 'لا يمكن تغيير نوع القناة.'],

    ['host and port are required', 'الخادم والمنفذ مطلوبان'],
    ['encryption must be none, starttls or tls', 'التشفير يجب أن يكون none أو starttls أو tls'],
    [
        'port 587 uses STARTTLS; choose starttls, or tls with port 465',
        'المنفذ 587 يستخدم STARTTLS؛ اختر starttls، أو tls مع المنفذ 465',
    ],
    ['at least one recipient is required', 'مطلوب مستلم واحد على الأقل'],
    ['invalid recipient :value', 'مستلم غير صحيح :value'],
    ['invalid from address: :value', 'عنوان المرسل غير صحيح: :value'],
    ['bot token looks invalid (expected 123456:ABC...)', 'رمز البوت يبدو غير صحيح (المتوقع 123456:ABC...)'],
    ['bot token looks invalid', 'رمز البوت يبدو غير صحيح'],
    ['chat id must be a number or @channelname', 'معرّف المحادثة يجب أن يكون رقمًا أو ‎@channelname'],

    ['name is required and must be short', 'الاسم مطلوب ويجب أن يكون قصيرًا'],
    ['for must be between 0 and 24h', 'مدة الاستمرار يجب أن تكون بين 0 و 24h'],
    ['severity must be info, warning or critical', 'الخطورة يجب أن تكون info أو warning أو critical'],
    ['on_fail_severity must be info, warning or critical', 'خطورة الفشل يجب أن تكون info أو warning أو critical'],
    ['server.offline rules can only notify', 'قواعد انقطاع الخادم يمكنها التنبيه فقط'],
    [
        'a server rule that repairs must name a service kind in action_kind',
        'قاعدة الخادم التي تُصلح يجب أن تحدد نوع الخدمة',
    ],
    ['protected services can only notify', 'الخدمات المحمية يمكن التنبيه عنها فقط'],
    ['max_attempts must be between 1 and :max', 'عدد المحاولات يجب أن يكون بين 1 و :max'],
    ['backoff steps must be between 0 and 1h', 'فترات الانتظار يجب أن تكون بين 0 و 1h'],
    ['too many backoff steps', 'فترات انتظار كثيرة'],
    ['then must be restart, reload or notify', 'الإجراء يجب أن يكون إعادة تشغيل أو إعادة تحميل أو تنبيه'],
    ['cooldown must be between 0 and 7 days', 'فترة التهدئة يجب أن تكون بين 0 و 7 أيام'],
    ['metric :metric does not apply to target :target', 'المقياس :metric لا ينطبق على الهدف :target'],
    ['operator :op is not valid for :metric', 'المعامل :op غير صالح للمقياس :metric'],
    [':metric needs a non-negative number', ':metric يحتاج رقمًا غير سالب'],
    ['invalid duration :value', 'مدة غير صحيحة :value'],
];

// Field names as the framework writes them (snake_case with spaces).
const attributes: Record<string, string> = {
    name: 'الاسم',
    email: 'البريد الإلكتروني',
    password: 'كلمة المرور',
    'current password': 'كلمة المرور الحالية',
    'password confirmation': 'تأكيد كلمة المرور',
    'hub url': 'عنوان المركز',
    description: 'الوصف',
    type: 'النوع',
    language: 'اللغة',
    'scope type': 'النطاق',
    'scope id': 'الهدف',
    'min severity': 'أقل خطورة',
    events: 'الأحداث',
    action: 'الإجراء',
    'offline seconds': 'مهلة الانقطاع',
    'retention raw hours': 'مدة حفظ البيانات الخام',
    'retention minute days': 'مدة حفظ بيانات الدقيقة',
    'retention hour days': 'مدة حفظ بيانات الساعة',
    'bot token': 'رمز البوت',
    'custom units': 'وحدات systemd',
};

const compiled = templates.map(([english, arabic]) => {
    const names: string[] = [];
    const pattern = english
        .split(/(:[a-z]+)/)
        .map((part) => {
            if (/^:[a-z]+$/.test(part)) {
                names.push(part.slice(1));
                return '(.+?)';
            }
            return part.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
        })
        .join('');
    return { regex: new RegExp(`^${pattern}$`), names, arabic };
});

export function translateError(message: string, locale: Locale): string {
    if (locale !== 'ar' || !message) {
        return message;
    }
    for (const { regex, names, arabic } of compiled) {
        const match = regex.exec(message);
        if (!match) {
            continue;
        }
        return names.reduce((text, name, i) => {
            let value = match[i + 1];
            if (name === 'attribute' || name === 'other') {
                value = attributes[value.toLowerCase()] ?? value;
            }
            return text.replaceAll(`:${name}`, value);
        }, arabic);
    }
    return message;
}
