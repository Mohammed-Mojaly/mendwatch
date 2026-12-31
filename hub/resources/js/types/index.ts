export interface AuthUser {
    id: number;
    name: string;
    email: string;
}

export interface JumpServer {
    id: number;
    name: string;
    hostname: string;
    status: string;
}

export interface SharedProps {
    name: string;
    status?: string | null;
    auth: { user: AuthUser | null };
    version: string;
    repository: string;
    open_incidents: number;
    /** Installed packages with a critical security problem. */
    security_critical: number;
    jump_servers?: JumpServer[] | null;
}

export interface Flash {
    success?: string;
    error?: string;
    detail?: string;
}

declare module '@inertiajs/core' {
    export interface InertiaConfig {
        sharedPageProps: SharedProps;
        flashDataType: Flash;
    }
}

export interface Paginator<T> {
    current_page: number;
    data: T[];
    first_page_url: string;
    from: number | null;
    last_page: number;
    last_page_url: string;
    links: { url: string | null; label: string; page?: number | null; active: boolean }[];
    next_page_url: string | null;
    path: string;
    per_page: number;
    prev_page_url: string | null;
    to: number | null;
    total: number;
}

export interface DiskInfo {
    mount: string;
    percent: number;
    total_bytes: number;
    used_bytes: number;
}

export interface Snapshot {
    at: string;
    cpu_percent: number;
    mem_percent: number;
    swap_percent: number;
    load1: number;
    disk_percent: number;
    uptime_seconds: number;
    mem_total_bytes?: number;
    disks: DiskInfo[] | null;
}

/** A service's process tree, or every other process with one command name. */
export interface TopProcess {
    name: string;
    service_id: number | null;
    processes: number;
    cpu_percent: number;
    memory_bytes: number;
}

/** The heaviest processes the agent saw when an incident's rule fired. */
export interface IncidentProcesses {
    at: string;
    metric: string;
    items: TopProcess[];
}

/** online, offline or unknown. */
export type ServerStatus = string;

export interface ServerGroup {
    id: number;
    name: string;
    description: string;
    created_at: string;
    updated_at: string;
    servers?: Server[];
    servers_count?: number;
}

export interface Server {
    id: number;
    name: string;
    hostname: string;
    os_id: string;
    os_name: string;
    os_version: string;
    os_pretty: string;
    kernel: string;
    arch: string;
    systemd_version: number;
    agent_version: string;
    protocol_version: number;
    detectors: string[] | null;
    status: ServerStatus;
    last_seen_at: string | null;
    connected_at: string | null;
    status_changed_at: string | null;
    boot_time: string | null;
    maintenance: boolean;
    exclusive_channels: boolean;
    custom_units: string[] | null;
    policy_version: number;
    latest: Snapshot | null;
    created_at: string;
    updated_at: string;
    groups?: ServerGroup[];
}

/** running, degraded, stopped or unknown. */
export type ServiceState = string;

export interface Service {
    id: number;
    server_id: number;
    service_key: string;
    name: string;
    kind: string;
    version: string;
    detector: string;
    unit: string;
    probes: Record<string, unknown>[] | null;
    protected: boolean;
    can_reload: boolean;
    has_test: boolean;
    present: boolean;
    state: ServiceState;
    state_changed_at: string | null;
    auto_heal: boolean;
    maintenance: boolean;
    cpu_percent: number;
    memory_bytes: number;
    last_sample_at: string | null;
    created_at: string;
    updated_at: string;
}

export interface Incident {
    id: number;
    server_id: number;
    service_id: number | null;
    service_key: string;
    rule_uid: string;
    rule_name: string;
    kind: string;
    severity: Severity;
    /** open or resolved. */
    status: string;
    heal_state: string;
    attempts: number;
    title: string;
    summary: string;
    opened_at: string;
    last_event_at: string;
    resolved_at: string | null;
    /** Set while people silenced an open incident. */
    ignored_at: string | null;
    closed_by_user: boolean;
    created_at: string;
    updated_at: string;
    server?: Server;
}

export interface IncidentEvent {
    id: number;
    incident_id: number;
    kind: string;
    message: string;
    data: Record<string, unknown> | null;
    at: string;
    created_at: string;
}

export interface AgentCommand {
    id: number;
    uid: string;
    server_id: number;
    service_key: string;
    action: string;
    status: string;
    result: string;
    user_id: number | null;
    created_at: string;
    updated_at: string;
}

/** info, warning or critical. */
export type Severity = string;

export type RuleValue = number | string;

export interface RuleDefinition {
    schema?: number;
    id: string;
    name: string;
    enabled: boolean;
    target: { type: string; value?: string };
    when: { metric: string; op: string; value: RuleValue; mount?: string };
    for: string;
    then: string;
    notify?: string;
    action_kind?: string;
    max_attempts?: number;
    backoff?: string[];
    cooldown?: string;
    severity: Severity;
    on_fail_severity?: string;
    skip_during_maintenance: boolean;
}

export interface RuleRow {
    id: number;
    uid: string;
    scope_type: string;
    scope_id: string;
    name: string;
    enabled: boolean;
    definition: RuleDefinition;
    is_default: boolean;
    created_at: string;
    updated_at: string;
}

export interface ScopeOption {
    id: string;
    label: string;
    extra?: string;
}

export interface ChannelBinding {
    id: number;
    notification_channel_id: number;
    scope_type: string;
    scope_id: string;
    min_severity: Severity;
    events: string[] | null;
    created_at: string;
    updated_at: string;
}

export interface ChannelSummary {
    host?: string;
    port?: number;
    encryption?: string;
    username?: string;
    from?: string;
    from_name?: string;
    recipients?: string[];
    insecure_skip_verify?: boolean;
    chat_id?: string;
    has_secret: boolean;
}

export interface Channel {
    id: number;
    /** smtp or telegram. */
    type: string;
    name: string;
    enabled: boolean;
    verified_at: string | null;
    healthy: boolean;
    consecutive_failures: number;
    last_error: string;
    last_success_at: string | null;
    last_failure_at: string | null;
    rate_per_minute: number;
    created_at: string;
    updated_at: string;
    bindings?: ChannelBinding[];
    summary: ChannelSummary;
}

export interface User {
    id: number;
    name: string;
    email: string;
    email_verified_at: string | null;
    created_at: string;
    updated_at: string;
}

export interface AuditEntry {
    id: number;
    user_id: number | null;
    action: string;
    subject_type: string;
    subject_id: string;
    details: Record<string, unknown> | null;
    ip: string;
    created_at: string;
    user?: User;
}
