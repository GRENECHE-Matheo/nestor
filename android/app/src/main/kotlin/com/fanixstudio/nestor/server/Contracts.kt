package com.fanixstudio.nestor.server

import kotlinx.serialization.Serializable

// What Nestor answers, limited to what the app reads.

@Serializable
data class Answer<T>(val data: T)

@Serializable
data class PhoneLink(val id: String, val key: String)

@Serializable
data class PhoneAccess(
    val name: String = "",
    val owner: String = "",
    val permissions: List<String> = emptyList(),
    val home: HomeBoard? = null
) {
    fun may(permission: String) = permission in permissions
}

@Serializable
data class HomeBoard(val apps: List<HomeApp> = emptyList(), val sections: List<HomeSection> = emptyList(), val showAll: Boolean = false)

@Serializable
data class HomeApp(
    val id: String,
    val name: String = "",
    val url: String = "",
    val icon: String = "",
    val order: Int? = null,
    val hidden: Boolean? = null,
    val section: String = "",
    val manual: Boolean = false
)

@Serializable
data class HomeSection(val id: String, val name: String = "")

@Serializable
data class Container(
    val id: String,
    val names: List<String> = emptyList(),
    val image: String = "",
    val state: String = "",
    val status: String = "",
    val ports: List<Port> = emptyList(),
    val stoppedPorts: List<Port> = emptyList(),
    val labels: Map<String, String> = emptyMap(),
    val hostConfig: HostConfig = HostConfig()
)

@Serializable
data class HostConfig(val networkMode: String = "")

@Serializable
data class Port(val ip: String = "", val type: String = "", val privatePort: Int = 0, val publicPort: Int = 0)

@Serializable
data class ProjectReference(val name: String = "", val composeProjectName: String = "", val isArchived: Boolean = false)

@Serializable
data class AppGroup(val id: String, val name: String = "", val apps: List<AppGroupApp> = emptyList())

@Serializable
data class AppGroupApp(val composeProject: String = "")

@Serializable
data class UpdateInfo(val hasUpdate: Boolean = false)

@Serializable
data class UsageAlert(val code: String, val projectId: String = "", val name: String = "", val used: Long = 0, val limit: Long = 0)

@Serializable
data class SetupStatus(val required: Boolean)

@Serializable
data class ComputerList(val computers: List<Computer> = emptyList())

@Serializable
data class Computer(val id: String, val name: String, val online: Boolean? = null, val agent: ComputerAgent? = null)

/** The Nestor app of a PC: without it, Nestor can only turn the PC on. */
@Serializable
data class ComputerAgent(val connected: Boolean = false, val restart: Boolean = false)

enum class ComputerOrder(val code: String) { SHUTDOWN("shutdown"), RESTART("restart"), SLEEP("sleep") }

object Permission {
    const val SEE_APPS = "containers:list"
    const val SEE_PROJECTS = "projects:list"
    const val SEE_UPDATES = "image-updates:list"
    const val SEE_COMPUTERS = "computers:read"
    const val CONTROL_COMPUTERS = "computers:control"
}
