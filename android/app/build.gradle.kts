import groovy.json.JsonSlurper
import org.jetbrains.kotlin.gradle.dsl.JvmTarget

plugins {
    alias(libs.plugins.android.application)
    alias(libs.plugins.compose.compiler)
    alias(libs.plugins.kotlin.serialization)
}

/** One version for everything: the one of `.arcane.json`, checked on every pull request. */
val nestorVersion =
    (
        JsonSlurper().parseText(
            providers.fileContents(rootProject.layout.projectDirectory.file("../.arcane.json")).asText.get()
        ) as Map<*, *>
        )["version"] as String

/** 0.4.50 gives 4050: always higher than the version before, as Android requires. */
val nestorVersionCode = nestorVersion.split(".").fold(0) { code, part -> code * 1_000 + part.toInt() }

/** The release key only exists in the secrets of the repository. */
val releaseKey: String? = System.getenv("NESTOR_ANDROID_KEYSTORE")

android {
    namespace = "com.fanixstudio.nestor"
    compileSdk {
        version = release(37) { minorApiLevel = 1 }
    }

    defaultConfig {
        applicationId = "com.fanixstudio.nestor"
        minSdk = 26
        targetSdk = 36
        versionCode = nestorVersionCode
        versionName = nestorVersion
    }

    signingConfigs {
        if (releaseKey != null) {
            create("release") {
                storeFile = file(releaseKey)
                storePassword = System.getenv("NESTOR_ANDROID_KEYSTORE_PASSWORD")
                keyAlias = "nestor"
                keyPassword = System.getenv("NESTOR_ANDROID_KEYSTORE_PASSWORD")
            }
        }
    }

    buildTypes {
        debug {
            applicationIdSuffix = ".debug"
        }
        release {
            isMinifyEnabled = true
            isShrinkResources = true
            proguardFiles(getDefaultProguardFile("proguard-android-optimize.txt"), "proguard-rules.pro")
            signingConfig = signingConfigs.findByName("release")
        }
    }

    compileOptions {
        sourceCompatibility = JavaVersion.VERSION_17
        targetCompatibility = JavaVersion.VERSION_17
    }

    buildFeatures {
        compose = true
        buildConfig = true
    }

    androidResources {
        // Android then offers French and English in the settings of the app.
        generateLocaleConfig = true
    }

    // The language can be chosen in the app: a phone gets both.
    bundle {
        language {
            enableSplit = false
        }
    }

    lint {
        warningsAsErrors = true
        // Newer versions of the libraries come out every week: they must not break the build of a pull request.
        disable += setOf("AndroidGradlePluginVersion", "GradleDependency", "NewerVersionAvailable", "OldTargetApi")
    }
}

kotlin {
    compilerOptions {
        jvmTarget = JvmTarget.JVM_17
        allWarningsAsErrors = true
    }
}

/** `./gradlew ktlintFormat` tidies the Kotlin files, `ktlintCheck` says whether they are. */
val ktlint = configurations.create("ktlint")

for ((name, options) in mapOf("ktlintCheck" to emptyList(), "ktlintFormat" to listOf("--format"))) {
    tasks.register<JavaExec>(name) {
        group = "verification"
        classpath = ktlint
        mainClass = "com.pinterest.ktlint.Main"
        workingDir = rootDir
        jvmArgs("--add-opens=java.base/java.lang=ALL-UNNAMED")
        args(options + listOf("app/src/**/*.kt", "**/*.kts", "!**/build/**"))
    }
}

dependencies {
    "ktlint"(libs.ktlint) {
        attributes { attribute(Bundling.BUNDLING_ATTRIBUTE, objects.named(Bundling.EXTERNAL)) }
    }
    implementation(platform(libs.compose.bom))
    implementation(libs.activity.compose)
    implementation(libs.camera.camera2)
    implementation(libs.camera.lifecycle)
    implementation(libs.camera.view)
    implementation(libs.coil.compose)
    implementation(libs.coil.okhttp)
    implementation(libs.coil.svg)
    implementation(libs.compose.foundation)
    implementation(libs.compose.material3)
    implementation(libs.compose.ui)
    implementation(libs.core.ktx)
    implementation(libs.core.splashscreen)
    implementation(libs.glance.appwidget)
    implementation(libs.glance.material3)
    implementation(libs.lifecycle.runtime.compose)
    implementation(libs.lifecycle.viewmodel.compose)
    implementation(libs.okhttp)
    implementation(libs.serialization.json)
    implementation(libs.work.runtime)
    implementation(libs.zxing.core)
}
