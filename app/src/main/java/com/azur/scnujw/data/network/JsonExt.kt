package com.azur.scnujw.data.network

import kotlinx.serialization.json.JsonArray
import kotlinx.serialization.json.JsonElement
import kotlinx.serialization.json.JsonNull
import kotlinx.serialization.json.JsonObject
import kotlinx.serialization.json.JsonPrimitive
import kotlinx.serialization.json.contentOrNull

internal fun JsonElement?.objOrNull(): JsonObject? = this as? JsonObject
internal fun JsonElement?.arrOrNull(): JsonArray? = this as? JsonArray

internal fun JsonObject.text(vararg keys: String): String {
    for (key in keys) {
        val value = this[key] ?: continue
        if (value is JsonNull) continue
        val content = (value as? JsonPrimitive)?.contentOrNull ?: continue
        if (content.isNotBlank()) return content.trim()
    }
    return ""
}

internal fun JsonObject.long(vararg keys: String): Long {
    for (key in keys) {
        val raw = text(key)
        raw.toLongOrNull()?.let { return it }
        raw.toDoubleOrNull()?.let { return it.toLong() }
    }
    return 0L
}

internal fun JsonObject.double(vararg keys: String): Double {
    for (key in keys) {
        text(key).toDoubleOrNull()?.let { return it }
    }
    return -1.0
}

internal fun JsonObject.int(vararg keys: String): Int {
    for (key in keys) {
        text(key).toIntOrNull()?.let { return it }
        text(key).toDoubleOrNull()?.let { return it.toInt() }
    }
    return 0
}

internal fun JsonObject.array(vararg keys: String): JsonArray? {
    for (key in keys) {
        (this[key] as? JsonArray)?.let { return it }
    }
    return null
}

internal fun JsonObject.child(vararg keys: String): JsonObject? {
    for (key in keys) {
        (this[key] as? JsonObject)?.let { return it }
    }
    return null
}
