package com.fanixstudio.nestor.server

import java.io.IOException

/** Why Nestor did not do what was asked, in the few cases the app explains differently. */
sealed class NestorError(message: String? = null, cause: Throwable? = null) : IOException(message, cause) {
    /** Nobody answers: the server is off, or the phone is not at home. */
    class Unreachable(cause: Throwable? = null) : NestorError("unreachable", cause)

    /** The address is public and not protected by HTTPS. */
    class NotProtected : NestorError("not protected")

    /** Nestor no longer knows this phone. */
    class Unlinked : NestorError("unlinked")

    /** The one-time code is wrong, used or too old. */
    class WrongCode : NestorError("wrong code")

    class TooManyTries : NestorError("too many tries")

    /** The PC has no Nestor app that could turn it off. */
    class NoAppOnComputer : NestorError("no app on the computer")

    /** Something else, with the reason the server gives. */
    class Refused(val status: Int, val reason: String) : NestorError(reason)

    /** What answers is not a Nestor that knows phones. */
    class NotNestor(cause: Throwable? = null) : NestorError("not nestor", cause)
}
