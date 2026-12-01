# Heavy smoke test — תיעוד בעברית

English: [SMOKE-TEST.md](SMOKE-TEST.md) · Русский: [SMOKE-TEST.ru.md](SMOKE-TEST.ru.md).

זהו תרחיש זמני להעברת פריסת Compose שלמה. הוא מבוסס על דוגמאות Docker הרשמיות
ל־Compose ול־volumes, וכולל PostgreSQL, Redis ו־Nginx.

שיטת השחזור מבוססת על העיקרון שב־[NIST SP 800-34 Rev. 1](https://nvlpubs.nist.gov/nistpubs/legacy/sp/nistspecialpublication800-34r1.pdf):
יש לבדוק שחזור בסביבת יעד נפרדת, ולא להסתפק ביצירת ארכיון. זו שיטת בדיקה
הנדסית, לא הסמכת NIST.

התרחיש בודק:

- שלושה שירותים (services), שני named volumes ו־bind mount;
- עצירה מסודרת לפני export;
- העברת נתוני PostgreSQL ו־Redis;
- שמירת bind-mounted data;
- images של האפליקציה וה־helper image;
- מניפסט וסכומי ביקורת SHA-256;
- רשת Compose, dependencies ו־healthchecks לאחר import;
- דחיסה ומקביליות מוגבלת עבור volumes.

קובץ ה־Compose המלא, פקודות יצירת הנתונים והפקודות להרצה נמצאים ב־
[SMOKE-TEST.md](SMOKE-TEST.md). אחרי הבדיקה יש למחוק את ה־containers, ה־volumes,
הארכיון והתיקייה הזמנית.

## תוצאת הרצה שנבדקה

בבדיקה השתמשנו ב־100,000 שורות PostgreSQL וב־20,000 מפתחות Redis. ה־payload
לפני הדחיסה היה `572.7 MiB`, והארכיון הדחוס היה `158.2 MiB`.

הארכיון עבר אימות של 9 סכומי ביקורת ו־8 קובצי מניפסט. לאחר השחזור PostgreSQL החזיר
100,000 שורות, Redis החזיר את ה־marker, Nginx הגיש את הדף מתוך ה־bind mount,
וכל שלושת השירותים עברו למצב `healthy`.
