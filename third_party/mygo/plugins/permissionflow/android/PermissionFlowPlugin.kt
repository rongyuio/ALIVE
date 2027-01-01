package dev.mygo

import android.Manifest
import android.app.NotificationManager
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.net.Uri
import android.content.ActivityNotFoundException
import android.os.Build
import android.os.Environment
import android.provider.Settings
import org.json.JSONObject

class PermissionFlowPlugin : MyGoPlugin {
    /** The manifest's names of a permission, which an app declares (android.permissions). */
    private fun names(p: String): Array<String>? = when (p) {
        "camera" -> arrayOf(Manifest.permission.CAMERA)
        "microphone" -> arrayOf(Manifest.permission.RECORD_AUDIO)
        "photos" -> if (Build.VERSION.SDK_INT >= 33) arrayOf(Manifest.permission.READ_MEDIA_IMAGES) else arrayOf(Manifest.permission.READ_EXTERNAL_STORAGE)
        "contacts" -> arrayOf(Manifest.permission.READ_CONTACTS)
        "location" -> arrayOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION)
        "bluetooth" -> bluetoothPermissions(Build.VERSION.SDK_INT, declaredPermissions())
        "calendars" -> arrayOf(Manifest.permission.READ_CALENDAR, Manifest.permission.WRITE_CALENDAR)
        "notifications" -> if (Build.VERSION.SDK_INT >= 33) arrayOf(Manifest.permission.POST_NOTIFICATIONS) else emptyArray()
        // All files access from Android 11, which only Settings gives;
        // before, the storage permissions' prompt.
        "full-disk-access" -> if (allFiles) arrayOf(Manifest.permission.MANAGE_EXTERNAL_STORAGE) else arrayOf(Manifest.permission.READ_EXTERNAL_STORAGE, Manifest.permission.WRITE_EXTERNAL_STORAGE)
        else -> null
    }

    /** Whether full-disk-access is All files access, a switch in Settings with no prompt. */
    private val allFiles get() = Build.VERSION.SDK_INT >= 30

    private val asked get() = PluginHost.context.getSharedPreferences("mygo.permissions", Context.MODE_PRIVATE)

    private fun status(p: String, perms: Array<String>): String {
        val ctx = PluginHost.context
        if (p == "full-disk-access" && allFiles) {
            return if (Environment.isExternalStorageManager()) "granted" else "denied"
        }
        if (p == "notifications" && !(ctx.getSystemService(Context.NOTIFICATION_SERVICE) as NotificationManager).areNotificationsEnabled()) {
            return if (asked.getBoolean(p, false) || perms.isEmpty()) "denied" else "notDetermined"
        }
        if (PluginHost.hasPermissions(perms)) return "granted"
        return if (asked.getBoolean(p, false)) "denied" else "notDetermined"
    }

    private fun declaredPermissions(): Set<String> {
        val ctx = PluginHost.context
        val info = ctx.packageManager.getPackageInfo(ctx.packageName, PackageManager.GET_PERMISSIONS)
        return (info.requestedPermissions ?: emptyArray()).toSet()
    }

    /** Whether the app's manifest names them: Android turns down others without a word. */
    private fun declared(perms: Array<String>): Boolean {
        val listed = declaredPermissions()
        return perms.all { it in listed }
    }

    override fun call(method: String, args: JSONObject, reply: PluginReply) {
        val p = args.optString("permission")
        val perms = names(p)
        when (method) {
            "check" -> if (perms == null) reply.failure(PluginFailure("Unsupported")) else reply.success(JSONObject().put("status", status(p, perms)))
            "request" -> {
                if (perms == null) {
                    reply.failure(PluginFailure("Unsupported"))
                    return
                }
                if (!declared(perms)) {
                    reply.failure(PluginFailure("NoUsageDescription", "android.permissions lacks ${perms.joinToString()}"))
                    return
                }
                // No prompt: the user turns it on in Settings (openSettings).
                if (p == "full-disk-access" && allFiles) {
                    reply.success(JSONObject().put("status", status(p, perms)))
                    return
                }
                PluginHost.requestPermissions(perms) {
                    asked.edit().putBoolean(p, true).apply()
                    reply.success(JSONObject().put("status", status(p, perms)))
                }
            }
            "openSettings" -> {
                val ctx = PluginHost.context
                val from = PluginHost.activity ?: ctx
                val pkg = Uri.parse("package:" + ctx.packageName)
                if (p == "full-disk-access" && allFiles) {
                    // Settings lists only the apps that declare it.
                    if (!declared(perms!!)) {
                        reply.failure(PluginFailure("NoUsageDescription", "android.permissions lacks ${perms.joinToString()}"))
                        return
                    }
                    // The app's own switch, or the list of apps where a
                    // device's Settings lacks the page.
                    try {
                        from.startActivity(Intent(Settings.ACTION_MANAGE_APP_ALL_FILES_ACCESS_PERMISSION, pkg).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
                    } catch (e: ActivityNotFoundException) {
                        from.startActivity(Intent(Settings.ACTION_MANAGE_ALL_FILES_ACCESS_PERMISSION).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
                    }
                    reply.success(null)
                    return
                }
                val i = Intent(Settings.ACTION_APPLICATION_DETAILS_SETTINGS, pkg)
                from.startActivity(i.addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
                reply.success(null)
            }
            else -> reply.failure(PluginFailure("NoMethod", method))
        }
    }

    companion object {
        private const val BLUETOOTH_CONNECT = "android.permission.BLUETOOTH_CONNECT"
        private const val BLUETOOTH_SCAN = "android.permission.BLUETOOTH_SCAN"
        private const val BLUETOOTH_ADVERTISE = "android.permission.BLUETOOTH_ADVERTISE"

        /**
         * Runtime permissions required for Bluetooth on Android:
         * - API 31+: whichever of BLUETOOTH_CONNECT, BLUETOOTH_SCAN, and
         *   BLUETOOTH_ADVERTISE the manifest declares (defaulting to
         *   BLUETOOTH_CONNECT when none are declared so Request fails with
         *   NoUsageDescription instead of reporting Granted).
         * - API <= 30: apps that scan (declaring BLUETOOTH_SCAN or
         *   BLUETOOTH_ADMIN) require ACCESS_FINE_LOCATION on API 29-30, or
         *   ACCESS_FINE_LOCATION / ACCESS_COARSE_LOCATION on API 26-28;
         *   connect-only apps need no runtime permission before API 31.
         */
        internal fun bluetoothPermissions(sdkInt: Int, declared: Set<String>): Array<String> {
            if (sdkInt >= 31) {
                val needed = listOf(BLUETOOTH_CONNECT, BLUETOOTH_SCAN, BLUETOOTH_ADVERTISE).filter { it in declared }
                return if (needed.isNotEmpty()) needed.toTypedArray() else arrayOf(BLUETOOTH_CONNECT)
            }
            if (BLUETOOTH_SCAN !in declared && Manifest.permission.BLUETOOTH_ADMIN !in declared) {
                return emptyArray()
            }
            val fine = Manifest.permission.ACCESS_FINE_LOCATION
            val coarse = Manifest.permission.ACCESS_COARSE_LOCATION
            if (sdkInt >= 29) {
                return arrayOf(fine)
            }
            val hasFine = fine in declared
            val hasCoarse = coarse in declared
            return when {
                hasFine && hasCoarse -> arrayOf(fine, coarse)
                hasCoarse -> arrayOf(coarse)
                else -> arrayOf(fine)
            }
        }
    }
}
