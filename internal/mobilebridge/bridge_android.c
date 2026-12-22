//go:build android && cgo

#include <jni.h>
#include "_cgo_export.h"

static void event(JNIEnv *env, jclass cls, jlong id, jstring text, jint start, jint end, jint mark, jint limit) {
    jsize n = (*env)->GetStringLength(env, text);
    const jchar *chars = (*env)->GetStringChars(env, text, NULL);
    if (!chars) return;
    omniAndroidEvent(id, (uint16_t *)chars, n, start, end, mark, limit);
    (*env)->ReleaseStringChars(env, text, chars);
}

// The class lives as long as the VM. Never hold a global Activity reference.
static jclass bridge;
static jmethodID sendUI, glyph, power;
int omniInit(uintptr_t jni, uintptr_t ctx) {
    JNIEnv *env = (JNIEnv *)jni;
    jobject activity = (jobject)ctx;
    if ((*env)->PushLocalFrame(env, 12) != 0) return 0;
    int ok = 0;
    // FindClass from an attached Go thread uses the boot loader.
    jclass cls = (*env)->GetObjectClass(env, activity);
    if (!cls) goto end;
    jmethodID get = (*env)->GetMethodID(env, cls, "getClassLoader", "()Ljava/lang/ClassLoader;");
    if (!get) goto end;
    jobject loader = (*env)->CallObjectMethod(env, activity, get);
    if ((*env)->ExceptionCheck(env) || !loader) goto end;
    jclass loaderClass = (*env)->GetObjectClass(env, loader);
    if (!loaderClass) goto end;
    jmethodID load = (*env)->GetMethodID(env, loaderClass, "loadClass", "(Ljava/lang/String;)Ljava/lang/Class;");
    if (!load) goto end;
    jstring name = (*env)->NewStringUTF(env, "org.omnigo.OmniBridge");
    if (!name) goto end;
    jclass local = (*env)->CallObjectMethod(env, loader, load, name);
    if ((*env)->ExceptionCheck(env) || !local) goto end;
    JNINativeMethod callback = {"event", "(JLjava/lang/String;IIII)V", (void *)event};
    if ((*env)->RegisterNatives(env, local, &callback, 1) != 0) goto end;
    sendUI = (*env)->GetStaticMethodID(env, local, "dispatch", "(Landroid/app/Activity;Ljava/lang/String;JLjava/lang/String;[I)V");
    if (!sendUI) goto end;
    glyph = (*env)->GetStaticMethodID(env, local, "glyph", "(IF)[I");
    if (!glyph) goto end;
    power = (*env)->GetStaticMethodID(env, local, "power", "(Landroid/app/Activity;)I");
    if (!power) goto end;
    bridge = (*env)->NewGlobalRef(env,local);
    ok = bridge != NULL;
end:
    if ((*env)->ExceptionCheck(env)) (*env)->ExceptionClear(env);
    (*env)->PopLocalFrame(env, NULL);
    return ok;
}

int omniGlyph(uintptr_t jni, int codepoint, float size, int32_t *pixels, int capacity) {
    JNIEnv *env = (JNIEnv *)jni;
    jintArray data = (*env)->CallStaticObjectMethod(env, bridge, glyph, (jint)codepoint, (jfloat)size);
    if ((*env)->ExceptionCheck(env)) { (*env)->ExceptionClear(env); return 0; }
    if (!data) return 0;
    int n = (*env)->GetArrayLength(env, data);
    if (n > capacity) n = 0;
    if (n) (*env)->GetIntArrayRegion(env, data, 0, n, pixels);
    (*env)->DeleteLocalRef(env, data);
    return n;
}

int omniDispatch(uintptr_t jni, uintptr_t ctx, char *op, int64_t id, uint16_t *value, int len, int32_t *values, int count) {
    JNIEnv *env = (JNIEnv *)jni;
    jobject activity = (jobject)ctx;
    if ((*env)->PushLocalFrame(env, 4) != 0) return 0;
    int ok = 0;
    jstring action = (*env)->NewStringUTF(env, op);
    if (!action) goto end;
    jstring text = len ? (*env)->NewString(env, value, len) : (*env)->NewStringUTF(env, "");
    if (!text) goto end;
    jintArray args = (*env)->NewIntArray(env, count);
    if (!args) goto end;
    if (count) (*env)->SetIntArrayRegion(env, args, 0, count, values);
    if ((*env)->ExceptionCheck(env)) goto end;
    (*env)->CallStaticVoidMethod(env, bridge, sendUI, activity, action, (jlong)id, text, args);
    ok = !(*env)->ExceptionCheck(env);
end:
    if ((*env)->ExceptionCheck(env)) (*env)->ExceptionClear(env);
    (*env)->PopLocalFrame(env, NULL);
    return ok;
}

int omniPower(uintptr_t jni, uintptr_t ctx) {
    JNIEnv *env = (JNIEnv *)jni;
    int result = (*env)->CallStaticIntMethod(env, bridge, power, (jobject)ctx);
    if ((*env)->ExceptionCheck(env)) { (*env)->ExceptionClear(env); return -1; }
    return result;
}
