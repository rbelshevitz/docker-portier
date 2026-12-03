# docker-portier — תיעוד בעברית

[![CI](https://github.com/rbelshevitz/docker-portier/actions/workflows/ci.yml/badge.svg)](https://github.com/rbelshevitz/docker-portier/actions/workflows/ci.yml)
[![Release bundles](https://github.com/rbelshevitz/docker-portier/actions/workflows/release-bundles.yml/badge.svg)](https://github.com/rbelshevitz/docker-portier/actions/workflows/release-bundles.yml)
[![Go 1.27+](https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&logoColor=white)](https://go.dev/)
[![Docker Engine](https://img.shields.io/badge/Docker%20Engine-Compose%20Plugin%20v2-2496ED?logo=docker&logoColor=white)](https://docs.docker.com/compose/install/)

*הסבל של פריסות ה־Docker שלכם.*

`docker-portier` אורז פריסת Docker Compose לארכיון נייד, מאומת ומוכן להעברה
לשרת Linux אחר. הארכיון יכול לכלול את קובצי Compose, נתוני הרצה, images של
Docker, named volumes, bind mounts, מטא־דאטה וסכומי ביקורת SHA-256.

English: [README.md](README.md) · Русский: [README.ru.md](README.ru.md).

## למה Portier

- מעביר deployment שלם, לא רק תיקייה או volume בודד;
- `now` מציג את פריסות Compose הידועות ל־Docker Engine הנוכחי;
- `plan` בודק מראש images, volumes, mounts, רשתות, שטח פנוי ו־inodes;
- `verify` בודק את המניפסט ואת כל סכומי הביקורת SHA-256 לפני שינוי היעד;
- images של האפליקציה הם אופציונליים, ולכן ארכיונים רגילים נשארים קטנים יותר;
- helper image משובץ כדי לאפשר שחזור volumes ללא גישה ל־registry;
- העיבוד מתבצע בזרימה, עם מקביליות מוגבלת ודיווח על גודל הנתונים והארכיון;
- מתאים לעבודה ידנית, ל־CI/CD ולהעברה ברשת מבודדת;
- בינארי סטטי מוכן עבור `linux/amd64` ו־`linux/arm64`.

Portier אינו תחליף ל־Restic או Borg כמערכת גיבוי אינקרמנטלית לטווח ארוך. הוא
מתמקד בהעברה ברורה ובשחזור מאומת של פריסת Compose אחת.

## השימוש המעשי

Portier מתאים כאשר פריסת Compose שכבר פועלת צריכה לעבור לשרת Docker אחר
כחבילה אחת, ניתנת לבדיקה ולאימות:

- העברת אפליקציה self-hosted לשרת חדש ללא הרכבה ידנית של הפריסה;
- מסירת אפליקציה לסביבה מבודדת או ללא גישה ל־registry;
- קידום פריסת Compose שנבדקה מ־staging ל־production;
- תרגול disaster recovery באמצעות שחזור ליעד נפרד;
- שמירת קובצי Compose, images, volumes, נתוני bind mounts ומטא־דאטה יחד.

Portier אינו מחליף גיבוי native של מסד נתונים, סריקת images, ניטור או שמירה
אינקרמנטלית ארוכת טווח.

## המיקום של Portier

Portier נמצא בין שלוש קטגוריות מוכרות:

- סקריפטים של `docker run` ו־tar — מהירים, אך ללא הקשר Compose, inventory של
  images, preflight, verify ו־rollback;
- Restic, Borg וכלים דומים — טובים לגיבוי קבצים ול־retention, אך אינם מבינים
  את קשרי Docker ואת סמנטיקת Compose;
- Kubernetes, Swarm ו־Nomad — מיועדים לתזמור של fleet, ולכן כבדים מדי
  להעברה של פריסת Compose יחידה.

במשפט אחד: Portier הוא דרך בטוחה להעביר פריסת Docker Compose אחת בין שרתי
Linux. הוא אינו מערכת גיבוי, כלי לתזמור או פקודת `tar` חכמה.

## שאלות ותשובות

### אם כבר יש לי `compose.yaml`, מה Portier מוסיף?

קובצי Compose מתארים את הפריסה הרצויה: שירותים, images, mounts והגדרות. בדרך
כלל הם אינם כוללים את התוכן הנוכחי של named volumes או של נתוני bind mount,
שכבות images שנמצאות רק מקומית, מניפסט ארכיון מאומת או מנגנון rollback במקרה
של שחזור שנכשל חלקית.

Portier מעביר את הפריסה יחד עם המצב שנבחר:

```text
קובצי Compose והגדרות
+ images שנבחרו
+ נתוני named volumes ו־bind mounts
+ מניפסט וסכומי ביקורת
+ preflight, שחזור מדורג והגנה מפני rollback
```

התוצאה היא חבילת פריסה ניידת וניתנת לבדיקה, ולא רק עותק של קובץ Compose.

### מתי לא צריך את Portier?

אם הפרויקט stateless, כל ה־images זמינים ב־registry ואין צורך להעביר נתונים
מתמידים, ייתכן שמספיק להעתיק את קובצי Compose ולהריץ `docker compose up`.
Portier שימושי כאשר צריך להעביר גם את מצב הפריסה, ולאמת את השחזור ולהגן עליו
מפני כשל חלקי.

### האם Portier הוא כלי לגיבוי מסדי נתונים?

לא. Portier יכול ללכוד קובצי מסד נתונים כחלק מנתוני הפריסה, אך עקביות ברמת
האפליקציה עדיין דורשת dump native, snapshot עקבי או export hook מפורש. Portier
מספק את העברת הפריסה ואת בטיחות השחזור של הנתונים האלה; הוא אינו מסיק את
סמנטיקת הטרנזקציות של מסד הנתונים מתוך Docker.

## פקודות

```bash
docker-portier now
docker-portier plan myapp
docker-portier export myapp -o myapp.portier.tar.zst
docker-portier inspect myapp.portier.tar.zst
docker-portier verify myapp.portier.tar.zst
docker-portier import myapp.portier.tar.zst
```

`import` מאמת את הארכיון לפני השינוי, משחזר את הפרויקט ומפעיל אותו כברירת
מחדל. השתמשו ב־`--target` כדי לבחור תיקיית יעד וב־`--no-start` כדי לבצע שחזור
מוכן להפעלה בלי להפעיל את השירותים.

### קובצי Compose נדרשים עבור export

`export` מיועד בכוונה לפריסות Compose ודורש את קובצי הפרויקט המקוריים. כך
Portier יכול לשמור build context, קובצי env, profiles, הגדרות mounts ומשאבים
חיצוניים. קבוצה של containers פועלים ללא פרויקט Compose המקורי אינה ניתנת
לייצוא אמין כפריסת Portier מלאה.

Portier משתמש בשני המקורות: קובצי Compose מתארים את הפריסה המיועדת, ואילו
Docker daemon מספק את מצב ההרצה בפועל — containers, images, volumes, mounts,
רשתות ומטא־דאטה של Docker. תיקיית הפרויקט לבדה אינה מספיקה, וגם ה־runtime של
Docker לבדו אינו מספיק.

Portier אינו יוצר בשקט קובץ Compose מתוך פלט `docker inspect`: שחזור כזה עלול
לאבד את כוונת הפריסה וליצור ארכיון מטעה. ללא פרויקט המקור אפשר להשתמש ב־
`inspect` או `verify` עבור ארכיונים קיימים, או להכין פרויקט Compose במפורש לפני
הרצת `export`.

## פרופיל YAML אופציונלי

YAML אינו חובה ואינו מחליף את קובץ Compose. הוא שומר רק את מדיניות הארכיון
ומופעל במפורש:

```yaml
version: 1
project_dir: /opt/myapp
output: dist/myapp.portier.tar.zst
include_secrets: false
include_images: false
compression: default
workers: 1
compression_threads: 1
platform: linux/arm64
```

```bash
docker-portier export myapp --config .portier.yaml
```

ארגומנטים בשורת הפקודה גוברים על ערכי YAML. שדות לא מוכרים נדחים. אין לשמור
סיסמאות, קובצי `.env` או קובצי passphrase ב־repository.

## CI/CD

השתמשו בארכיון כ־pipeline artifact:

1. `export` יוצר את הארכיון;
2. `verify` בודק אותו לפני הפרסום;
3. שלב ה־deploy מוריד את ה־artifact ומריץ `import` בשרת היעד.

`verify` אינו דורש Docker ואינו משנה את השרת. עבור `import` נדרש Docker Engine
בשרת היעד. אין לכלול secrets ב־CI רגיל ללא מדיניות מפורשת לטיפול בהם.

## Images, Buildx ופלטפורמות

images של האפליקציה אינם נכללים כברירת מחדל. כדי ליצור שחזור ללא registry:

```bash
docker-portier export myapp --include-images -o myapp.portier.tar.zst
```

Portier מייצא images מתוך ה־Docker image store, לא מתוך Buildx cache. כאשר
משתמשים ב־Buildx driver שאינו `docker`, יש לבנות עם `--load` לפני הייצוא:

```bash
docker buildx build --load -t myapp:local .
```

השתמשו במזהי הפלטפורמה הנייטרליים של Docker: `linux/amd64` ו־`linux/arm64`.
הבינארי וה־helper image חייבים להתאים לפלטפורמת היעד, וגם images של האפליקציה
חייבים לתמוך בה. Portier אינו ממיר image מפלטפורמה אחת לאחרת.

סינון images באמצעות `--platform` דורש Docker Engine API 1.48 ומעלה, החל מ־
Docker Engine 28.0.0. ללא האפשרות הזו ניתן לייצא את גרסאות הפלטפורמה שכבר
נמצאות ב־image store המקומי.

## סביבה מבודדת והרשאות

Release bundle עבור `linux/amd64` או `linux/arm64` כולל בינארי תואם, helper tar
ו־`SHA256SUMS`. טענו את ה־helper ללא registry:

```bash
docker load -i helper/busybox-arm64.tar
```

ברוב ההתקנות אין צורך להריץ את Portier כ־root; נדרשת גישה ל־Docker daemon.
ב־rootful Docker סטנדרטי, גישה ל־Docker socket או השתייכות לקבוצת `docker` מעניקה
גישה מלאה ל־daemon. Rootless Docker ו־authorization plugins יכולים לשנות את
מודל ההרשאות. ל־`export` נדרשת הרשאת קריאה לפרויקט ול־bind mounts, ול־`import`
נדרשת הרשאת כתיבה לתיקיית היעד.

## הצפנה ומגבלות

הצפנה אינה מופעלת כברירת מחדל. השתמשו ב־`--encrypt` וב־`--passphrase-file` עבור
CI. קובצי `.env` נכללים כברירת מחדל. ערכים שנראים כמו secrets עוברים redaction
בארכיון לא מוצפן. כדי לשמור ערכי secrets מדויקים יש להשתמש ב־`--include-secrets`
וב־`--encrypt`; יש להתייחס לארכיון כזה כאל גיבוי של credentials.

Portier אינו יוצר או שומר את הסיסמה. מפעיל מזין אותה באופן אינטראקטיבי, או
מערכת הסודות של ה־CI מעבירה אותה דרך קובץ מוגן באמצעות `--passphrase-file`.
אותה סיסמה נדרשת גם עבור פעולות `verify`, `inspect`, `preflight` ו־`import`
מאוחרות יותר.

רשתות ו־volumes חיצוניים אינם מוחלפים אוטומטית. יש להכין אותם בשרת היעד. נתונים
שנכתבו רק ל־container writable layer אינם persistent data ניידים.

יש להפעיל את Portier על השרת שמחזיק ב־Docker daemon ובמערכת הקבצים של הפרויקט.
export דרך Docker context מרוחק נדחה, מפני שנתיבי bind mount מתייחסים לשרת
אחר.

מגבלות נוספות בנושא SELinux, הרשאות, storage drivers, mount propagation ו־
databases מתוארות ב־[Limitations.md](Limitations.md).

## הבסיס המתודולוגי לבדיקת שחזור

Portier פועל לפי עקרון בדיקת השחזור המתואר ב־[NIST SP 800-34
Rev. 1](https://nvlpubs.nist.gov/nistpubs/legacy/sp/nistspecialpublication800-34r1.pdf):
יצירת ארכיון בהצלחה אינה מוכיחה שהארכיון ניתן לשחזור. יש לאמת את הארכיון
ולשחזר אותו בסביבת יעד נפרדת. לכן ה־heavy smoke test מוחק את פריסת ה־Compose
המקורית ואת ה־volumes שלה, ולאחר מכן מייבא את הארכיון ובודק את מצב השירותים ואת
נתוני האפליקציה.

זו שיטת בדיקה הנדסית, לא הסמכת NIST ולא הצהרה על עמידה בדרישות רגולטוריות.

## דרישות בסיסיות

- Docker Engine ו־Docker CLI;
- Docker Compose Plugin v2 או חדש יותר;
- Linux עם הפלטפורמה `linux/amd64` או `linux/arm64`;
- הרשאה לגשת ל־Docker daemon;
- helper image `busybox:1.38.0` מקומית או מתוך release bundle.

## Smoke test

התרחיש הכבד עם PostgreSQL, Redis, Nginx, volumes ו־bind mount מתואר ב־
[SMOKE-TEST.he.md](SMOKE-TEST.he.md). התיעוד המלא באנגלית נמצא ב־
[SMOKE-TEST.md](SMOKE-TEST.md).

הנחיות להפעלת Portier ב־CI/CD, כולל הרשאות, סודות וארטיפקטים, נמצאות ב־
[CI.md](CI.md).
