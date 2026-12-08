# Soundingline Android client

This is a small installable client. It signs in to a Soundingline server with the dashboard username and password, calls `GET /api/v1/quota`, and shows the reset countdown, the will-it-last verdict, and the last-updated time. The password is kept only in the form. It is not written to disk.

The server address must be `https`, except `localhost`, `127.0.0.1`, and `10.0.2.2` (the emulator’s name for the host machine). Cleartext to any other host is refused in code and by the network security config.

The release APK in this checkout is signed with the debug key so it can be installed without a private keystore. That signature is for a release candidate, not a Play Store upload.

## Build

Install JDK 17 and Android SDK 34 (platform and build-tools). Then:

```bash
export ANDROID_HOME="$HOME/android-sdk"
cd android
gradle wrapper
./gradlew test assembleDebug assembleRelease
```

Outputs:

- `app/build/outputs/apk/debug/app-debug.apk`
- `app/build/outputs/apk/release/app-release.apk`

## Checks

`./gradlew test` runs the JVM tests for the address rule and the quota JSON.

An emulator is not required. `scripts/apk-lint.sh` opens each APK, checks that it contains `AndroidManifest.xml` and `classes.dex`, and checks that the manifest names `MainActivity`.
