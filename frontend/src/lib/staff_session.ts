export interface StaffSession {
    id: string
    ip: string | null
    userAgent: string | null
    createdAt: string
    expiresAt: string
    current: boolean
}

export type StaffSessionsResult =
    | {ok: true; sessions: StaffSession[]}
    | {ok: false; code: "network" | "unauthorized" | "server" | "invalid_response"}

export function parseStaffSessions(value: unknown): StaffSession[] | null {
    if (!value || typeof value !== "object" || !("sessions" in value) || !Array.isArray(value.sessions)) {
        return null
    }

    const sessions: StaffSession[] = []
    for (const session of value.sessions) {
        if (!session || typeof session !== "object" ||
            typeof session.id !== "string" || !/^[1-9]\d{0,18}$/.test(session.id) ||
            (session.ip !== null && typeof session.ip !== "string") ||
            (session.userAgent !== null && typeof session.userAgent !== "string") ||
            typeof session.createdAt !== "string" || !Number.isFinite(Date.parse(session.createdAt)) ||
            typeof session.expiresAt !== "string" || !Number.isFinite(Date.parse(session.expiresAt)) ||
            typeof session.current !== "boolean") {
            return null
        }
        sessions.push({
            id: session.id,
            ip: session.ip,
            userAgent: session.userAgent,
            createdAt: session.createdAt,
            expiresAt: session.expiresAt,
            current: session.current,
        })
    }
    return sessions
}
