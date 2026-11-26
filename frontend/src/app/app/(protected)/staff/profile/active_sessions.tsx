"use client"

import {useState, type SubmitEvent} from "react"
import {useRouter} from "next/navigation"
import {LogOut, Monitor, RefreshCw, Smartphone} from "lucide-react"
import {handleListSessions, handleLogoutSession} from "./actions"
import {Alert, AlertDescription} from "@/components/ui/alert"
import {Badge} from "@/components/ui/badge"
import {Button} from "@/components/ui/button"
import {Card} from "@/components/ui/card"
import {Dialog, DialogDescription, DialogHeader, DialogPanel, DialogPopup, DialogTitle, DialogTrigger} from "@/components/ui/dialog"
import {Field, FieldLabel} from "@/components/ui/field"
import {Input} from "@/components/ui/input"
import {Form} from "@/components/ui/form"
import {DialogClose, DialogFooter} from "@/components/ui/dialog"
import {useLocale} from "@/i18n/provider"
import {type StaffSession, type StaffSessionsResult} from "@/lib/staff_session"

export default function ActiveSessions({initialResult}: {initialResult: StaffSessionsResult}) {
    const {locale, t} = useLocale()
    const router = useRouter()
    const [result, setResult] = useState(initialResult)
    const [loading, setLoading] = useState(false)
    const [selected, setSelected] = useState<StaffSession | null>(null)
    const [password, setPassword] = useState("")
    const [loggingOut, setLoggingOut] = useState(false)
    const [logoutError, setLogoutError] = useState<string | null>(null)
    const dateFormat = new Intl.DateTimeFormat(locale === "pl" ? "pl-PL" : "en-GB", {
        dateStyle: "medium", timeStyle: "short", timeZone: "UTC",
    })

    async function refreshSessions() {
        if (loading) return
        setLoading(true)
        try {
            setResult(await handleListSessions())
        } finally {
            setLoading(false)
        }
    }

    function errorMessage() {
        if (result.ok) return ""
        if (result.code === "network") return t("profile.staff.sessions.error.network")
        if (result.code === "unauthorized") return t("profile.staff.sessions.error.unauthorized")
        if (result.code === "invalid_response") return t("profile.staff.sessions.error.invalidResponse")
        return t("profile.staff.sessions.error.server")
    }

    function selectSession(session: StaffSession) {
        setSelected(session)
        setPassword("")
        setLogoutError(null)
    }

    function closeConfirmation(open: boolean) {
        if (open || loggingOut) return
        setSelected(null)
        setPassword("")
        setLogoutError(null)
    }

    async function logoutSession(event: SubmitEvent<HTMLFormElement>) {
        event.preventDefault()
        if (!selected || !password || loggingOut) return
        setLoggingOut(true)
        setLogoutError(null)
        try {
            const response = await handleLogoutSession(selected.id, password)
            if (!response.ok) {
                if (response.code === "incorrect_password") setLogoutError(t("profile.staff.sessions.logout.incorrectPassword"))
                else if (response.code === "invalid_input") setLogoutError(t("profile.staff.sessions.logout.passwordRequired"))
                else if (response.code === "not_found") setLogoutError(t("profile.staff.sessions.logout.notFound"))
                else if (response.code === "unauthorized") setLogoutError(t("profile.staff.sessions.error.unauthorized"))
                else if (response.code === "network") setLogoutError(t("profile.staff.sessions.error.network"))
                else setLogoutError(t("profile.staff.sessions.logout.error"))
                return
            }
            setPassword("")
            setSelected(null)
            if (response.current) {
                router.replace("/auth/login")
                router.refresh()
                return
            }
            setResult((current) => current.ok
                ? {ok: true, sessions: current.sessions.filter((session) => session.id !== selected.id)}
                : current)
        } finally {
            setLoggingOut(false)
        }
    }

    return (
        <Dialog>
            <Card className="p-5 sm:p-8">
                <div className="flex flex-wrap items-center justify-between gap-4">
                    <div>
                        <h2 className="text-lg font-semibold tracking-tight">{t("profile.staff.sessions.title")}</h2>
                        <p className="mt-1 text-sm text-muted-foreground">{t("profile.staff.sessions.description")}</p>
                    </div>
                    <DialogTrigger render={<Button type="button" variant="outline" />}>
                        <Monitor /> {t("profile.staff.sessions.view")}
                    </DialogTrigger>
                </div>
            </Card>

            <DialogPopup className="sm:max-w-xl">
                <DialogHeader>
                    <DialogTitle>{t("profile.staff.sessions.title")}</DialogTitle>
                    <DialogDescription>{t("profile.staff.sessions.description")}</DialogDescription>
                </DialogHeader>
                <DialogPanel aria-busy={loading}>
                    <div className="mb-5 flex justify-end">
                        <Button type="button" variant="outline" size="sm" onClick={refreshSessions} loading={loading} disabled={loading}>
                            <RefreshCw /> {t("profile.staff.sessions.refresh")}
                        </Button>
                    </div>

                    {!result.ok ? (
                        <Alert variant="error" role="alert">
                            <AlertDescription>{errorMessage()}</AlertDescription>
                        </Alert>
                    ) : result.sessions.length === 0 ? (
                        <p className="text-sm text-muted-foreground">{t("profile.staff.sessions.empty")}</p>
                    ) : (
                        <ul className="divide-y divide-border">
                            {result.sessions.map((session) => {
                                const mobile = /Android|iPhone|iPad|Mobile/i.test(session.userAgent ?? "")
                                const DeviceIcon = mobile ? Smartphone : Monitor
                                return (
                                    <li key={session.id} className="flex gap-3 py-4 first:pt-0 last:pb-0">
                                        <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-muted text-muted-foreground">
                                            <DeviceIcon className="size-5" />
                                        </div>
                                        <div className="min-w-0 flex-1 space-y-2">
                                            <div className="flex flex-wrap items-center gap-2">
                                                <p className="text-sm font-medium">{t(mobile ? "profile.staff.sessions.mobile" : "profile.staff.sessions.browser")}</p>
                                                {session.current && <Badge variant="success">{t("profile.staff.sessions.current")}</Badge>}
                                            </div>
                                            <p className="break-words text-xs text-muted-foreground">{session.userAgent || t("profile.staff.sessions.unknownDevice")}</p>
                                            <dl className="grid gap-1 text-xs text-muted-foreground">
                                                <div className="flex flex-wrap gap-x-2"><dt>{t("profile.staff.sessions.ip")}</dt><dd className="break-all">{session.ip || t("profile.staff.sessions.unknownIP")}</dd></div>
                                                <div className="flex flex-wrap gap-x-2"><dt>{t("profile.staff.sessions.created")}</dt><dd><time dateTime={session.createdAt}>{dateFormat.format(new Date(session.createdAt))} UTC</time></dd></div>
                                                <div className="flex flex-wrap gap-x-2"><dt>{t("profile.staff.sessions.expires")}</dt><dd><time dateTime={session.expiresAt}>{dateFormat.format(new Date(session.expiresAt))} UTC</time></dd></div>
                                            </dl>
                                            <Button type="button" variant="outline" size="sm" onClick={() => selectSession(session)} disabled={loading || loggingOut}>
                                                <LogOut /> {t("profile.staff.sessions.logout.button")}
                                            </Button>
                                        </div>
                                    </li>
                                )
                            })}
                        </ul>
                    )}
                </DialogPanel>
            </DialogPopup>

            <Dialog open={selected !== null} onOpenChange={closeConfirmation}>
                <DialogPopup closeProps={{disabled: loggingOut}}>
                    <DialogHeader>
                        <DialogTitle>{t("profile.staff.sessions.logout.title")}</DialogTitle>
                        <DialogDescription>{t(selected?.current ? "profile.staff.sessions.logout.currentDescription" : "profile.staff.sessions.logout.description")}</DialogDescription>
                    </DialogHeader>
                    <Form className="contents" onSubmit={logoutSession}>
                        <DialogPanel className="space-y-5">
                            <p className="break-words text-sm text-muted-foreground">{selected?.userAgent || t("profile.staff.sessions.unknownDevice")}{selected?.ip ? ` · ${selected.ip}` : ""}</p>
                            <Field>
                                <FieldLabel htmlFor="session-logout-password">{t("profile.staff.sessions.logout.password")}</FieldLabel>
                                <Input id="session-logout-password" type="password" autoComplete="current-password" value={password} onChange={(event) => setPassword(event.target.value)} disabled={loggingOut} required />
                            </Field>
                            {logoutError && <Alert variant="error"><AlertDescription>{logoutError}</AlertDescription></Alert>}
                        </DialogPanel>
                        <DialogFooter>
                            <DialogClose render={<Button type="button" variant="outline" />} disabled={loggingOut}>
                                {t("common.cancel")}
                            </DialogClose>
                            <Button type="submit" variant="destructive" loading={loggingOut} disabled={loggingOut || !password}>
                                <LogOut /> {t("profile.staff.sessions.logout.button")}
                            </Button>
                        </DialogFooter>
                    </Form>
                </DialogPopup>
            </Dialog>
        </Dialog>
    )
}
