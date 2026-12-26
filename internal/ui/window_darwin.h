// What the Go part calls. The Objective-C part calls back the functions that Go exports.

void matocareRunLoop(void);
void matocareQuitWhenIdle(void);
void matocareAlertReset(void);
void matocareAlertCancel(void);
int matocareAlert(const char *text, const char *first, const char *second);
char *matocareLocale(void);
