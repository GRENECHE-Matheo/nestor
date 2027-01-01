# Crash reports stay readable.
-keepattributes SourceFile,LineNumberTable
-renamesourcefileattribute SourceFile

# The home screen finds the widget and the action of its button by name, also after an update.
-keep class * implements androidx.glance.appwidget.action.ActionCallback { <init>(); }
-keepnames class * extends androidx.glance.appwidget.GlanceAppWidget
