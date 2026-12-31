// Core types matching Go backend models

export type EngineType = 
  | 'gre-frp' 
  | 'gre-link' 
  | 'backhaul' 
  | 'xray' 
  | 'baqer' 
  | 'spoof' 
  | 'raket' 
  | 'sarab';

export type GRECoverType = 'direct' | 'wss' | '6to4' | '4in6';
export type TunnelProtocol = 'tcp' | 'udp';
export type TunnelStatus = 'stopped' | 'running' | 'degraded' | 'error';
export type NodeStatus = 'online' | 'offline' | 'warning';
export type HealthStatus = 'ok' | 'warning' | 'critical' | 'unknown';
export type ClusterStrategy = 'failover' | 'balance' | 'sticky' | 'least_latency' | 'least_conns';
export type LicenseType = 'free' | 'pro' | 'trial';

export interface Settings {
  version: number;
  panel_port: number;
  panel_path: string;
  admin_user: string;
  admin_hash: string;
  session_secret: string;
  totp_secret?: string;
  totp_enabled: boolean;
  role: 'hub' | 'node';
  node_id: string;
  node_name: string;
  listen_addr: string;
  agent_port: number;
  agent_listen: string;
  agent_token: string;
  public_ip: string;
  hub_agent_url?: string;
  hub_gre_ip?: string;
  dry_run: boolean;
  frps_binary?: string;
  frpc_binary?: string;
  xray_binary?: string;
  backhaul_binary?: string;
  telegram_token?: string;
  telegram_chat?: string;
  webhook_url?: string;
  initialized_at: string;
  updated_at: string;
  // Extended settings
  xui_settings?: XUISettings;
  telegram_bot?: TelegramBotConfig;
  webhook_config?: WebhookConfig;
  license?: License;
}

export interface XUISettings {
  url: string;
  username: string;
  password: string;
  web_base_path: string;
  cookie?: string;
  enabled: boolean;
  inbound_id: number;
  protocol: string;
}

export interface TelegramBotConfig {
  enabled: boolean;
  token: string;
  chat_id: number;
  admin_ids: number[];
  webhook_url: string;
}

export interface WebhookConfig {
  enabled: boolean;
  url: string;
  secret: string;
  events: string[];
  timeout_sec: number;
  retries: number;
}

export interface License {
  id: string;
  type: LicenseType;
  key: string;
  issued_to: string;
  max_tunnels: number;
  max_nodes: number;
  expires_at: string;
  features: string[];
  issued_at: string;
  updated_at: string;
  is_valid: boolean;
  hardware_id?: string;
}

export interface Metrics {
  hostname: string;
  os: string;
  arch: string;
  num_cpu: number;
  uptime_sec: number;
  load1: number;
  load5: number;
  load15: number;
  cpu_percent: number;
  mem_total: number;
  mem_used: number;
  disk_total: number;
  disk_used: number;
  rx_bytes: number;
  tx_bytes: number;
  rx_rate: number;
  tx_rate: number;
  timestamp: string;
}

export interface Node {
  id: string;
  name: string;
  public_ip: string;
  region?: string;
  provider?: string;
  agent_url: string;
  agent_token: string;
  enabled: boolean;
  online: boolean;
  last_seen?: string;
  latency_ms: number;
  last_error?: string;
  metrics: Metrics;
  created_at: string;
  updated_at: string;
}

export interface Tunnel {
  id: string;
  name: string;
  node_id: string;
  engine: EngineType;
  protocol: TunnelProtocol;
  enabled: boolean;
  auto_start: boolean;
  auto_restart: boolean;
  hub_public_ip?: string;
  hub_iface?: string;
  gre_local_ip?: string;
  gre_remote_ip?: string;
  gre_key?: number;
  control_port: number;
  public_port: number;
  target_host?: string;
  target_port?: number;
  secret?: string;
  path?: string;
  engine_config?: Record<string, any>;
  status: TunnelStatus;
  status_message?: string;
  last_check?: string;
  latency_ms?: number;
  rx_bytes?: number;
  tx_bytes?: number;
  created_at: string;
  updated_at: string;
}

export interface TunnelHealth {
  tunnel_id: string;
  overall: HealthStatus;
  carriers: CarrierHealth[];
  active_carrier: string;
  last_check_at: string;
  next_check_at: string;
  uptime_sec: number;
  rx_bytes: number;
  tx_bytes: number;
  rx_rate: number;
  tx_rate: number;
}

export interface CarrierHealth {
  engine: EngineType;
  cover?: GRECoverType;
  reachable: boolean;
  latency_ms: number;
  loss_pct: number;
  last_tested_at: string;
  message?: string;
}

export interface NodeHealth {
  node_id: string;
  online: boolean;
  latency_ms: number;
  last_seen_at: string;
  tunnels: TunnelHealth[];
  hub_reachable: boolean;
  hub_latency_ms: number;
  metrics: Metrics;
}

export interface TunnelEngineInfo {
  name: string;
  label: string;
  description: string;
  requires_gre: boolean;
  binary: string;
  protocols: string[];
  ready: boolean;
  ready_note?: string;
}

export interface AutopilotConfig {
  enabled: boolean;
  check_interval_sec: number;
  failure_threshold: number;
  recovery_threshold: number;
  min_latency_ms: number;
  max_latency_ms: number;
  max_loss_pct: number;
  preferred_carriers: string[];
  allowed_carriers: string[];
  cooldown_sec: number;
  notify_on_switch: boolean;
}

export interface CarrierSwitchEvent {
  id: string;
  tunnel_id: string;
  from_carrier: string;
  to_carrier: string;
  reason: string;
  from_latency: number;
  to_latency: number;
  from_loss: number;
  to_loss: number;
  triggered_by: 'autopilot' | 'manual' | 'watchdog';
  created_at: string;
  success: boolean;
  error_message?: string;
}

export interface ClusterConfig {
  id: string;
  name: string;
  strategy: ClusterStrategy;
  hub_port: number;
  enabled: boolean;
  max_concurrent: number;
  sticky_timeout_sec: number;
  health_check_sec: number;
  nodes: ClusterNode[];
  created_at: string;
  updated_at: string;
}

export interface ClusterNode {
  node_id: string;
  weight: number;
  priority: number;
  max_conns: number;
  enabled: boolean;
  backup_only: boolean;
  latency_ms: number;
  online: boolean;
  last_check_at: string;
}

export interface PathTestConfig {
  target_hub_ip: string;
  target_node_ip: string;
  engines: string[];
  covers: string[];
  duration_sec: number;
  packet_size: number;
  interval_ms: number;
  timeout_sec: number;
  concurrency: number;
}

export interface PathTestResult {
  target: string;
  reachable: boolean;
  samples: number[];
  min_ms: number;
  avg_ms: number;
  max_ms: number;
  jitter_ms: number;
  loss_pct: number;
  message?: string;
  tested_at: string;
}

export interface PathTestResultSummary {
  target_node_ip: string;
  tested_at: string;
  duration_sec: number;
  results: PathTestResult[];
  best_carrier: string;
  recommend: string;
}

export interface DownloadConfig {
  enabled: boolean;
  address: string;
  network: string;
  security: string;
  sni?: string;
  fp?: string;
  public_key?: string;
  short_id?: string;
  spider_x?: string;
  path?: string;
  host?: string;
  mode?: string;
  extra?: string;
}

export interface Plan {
  id: string;
  name: string;
  description: string;
  price: number;
  duration_days: number;
  traffic_gb: number;
  speed_mbps: number;
  max_conns: number;
  protocols: string[];
  engines: string[];
  is_active: boolean;
  is_public: boolean;
  sort_order: number;
  created_at: string;
  updated_at: string;
}

export interface Customer {
  id: string;
  name: string;
  email: string;
  phone: string;
  telegram_id?: number;
  plan_id: string;
  plan?: Plan;
  expires_at: string;
  traffic_used: number;
  traffic_limit: number;
  speed_limit: number;
  max_conns: number;
  is_active: boolean;
  is_expired: boolean;
  is_blocked: boolean;
  sub_token: string;
  sub_url: string;
  notes: string;
  created_at: string;
  updated_at: string;
  last_login_at?: string;
}

export interface CustomerTunnel {
  id: string;
  customer_id: string;
  tunnel_id: string;
  email: string;
  sub_id: string;
  uuid: string;
  expires_at: string;
  traffic_limit: number;
  speed_limit: number;
  is_active: boolean;
  created_at: string;
  updated_at: string;
}

export interface XUIInbound {
  id: number;
  port: number;
  protocol: string;
  tag: string;
  listen: string;
  remark: string;
  enable: boolean;
  settings: string;
  streamSettings: string;
  sniffing: string;
  allocate: string;
  stats?: XUIInboundStats;
  created_at: string;
  updated_at: string;
}

export interface XUIInboundStats {
  total: number;
  uplink: number;
  downlink: number;
}

export interface XUIClient {
  id: string;
  email: string;
  enable: boolean;
  expiryTime: number;
  totalGB: number;
  reset: number;
  subId: string;
  flow?: string;
  created_at: string;
  updated_at: string;
}

export interface XUIInboundSettings {
  clients: XUIClient[];
}

export interface XUIStreamSettings {
  network: string;
  xhttpSettings?: {
    host: string;
    path: string;
    mode: string;
    headerType: string;
    maxUploadSize?: number;
    minUploadInterval?: number;
    downloadSettings?: DownloadConfig;
  };
  security: string;
  realitySettings?: {
    show: boolean;
    dest: string;
    serverNames: string[];
    privateKey: string;
    publicKey: string;
    shortIds: string[];
    spiderX: string;
  };
}

export interface RealityConfig {
  Dest: string;
  ServerName: string;
  PrivateKey: string;
  PublicKey: string;
  ShortID: string;
  SpiderX: string;
}

export interface AuditEntry {
  id: string;
  time: string;
  user: string;
  action: string;
  target?: string;
  detail?: string;
  ip?: string;
}

export interface ApplyRequest {
  tunnel: Tunnel;
  hub_public_ip: string;
  hub_gre_ip: string;
  node_public_ip: string;
  node_gre_ip: string;
}

export interface SetupBundle {
  kind: string;
  version: number;
  hub_public_ip: string;
  hub_agent_url: string;
  hub_token?: string;
  node: Node;
  created_at: string;
}

export interface AgentTunnelStatus {
  id: string;
  engine: string;
  active: boolean;
  status: string;
  message?: string;
  target_port?: number;
  latency_ms?: number;
  rx_bytes?: number;
  tx_bytes?: number;
  updated_at: string;
}

export interface AgentStatus {
  node_id: string;
  node_name: string;
  version: string;
  time: string;
  metrics: Metrics;
  tunnels: Record<string, AgentTunnelStatus>;
  hub_reachable: boolean;
  hub_latency_ms: number;
}

// API Response types
export interface APIResponse<T = any> {
  success: boolean;
  message?: string;
  data?: T;
  error?: string;
}

export interface PaginatedResponse<T> {
  items: T[];
  total: number;
  page: number;
  page_size: number;
  total_pages: number;
}

// UI State types
export interface SidebarItem {
  key: string;
  label: string;
  icon: React.ReactNode;
  children?: SidebarItem[];
  badge?: string | number;
}

export interface NotificationItem {
  id: string;
  type: 'success' | 'info' | 'warning' | 'error';
  title: string;
  description?: string;
  time: string;
  read: boolean;
  action?: {
    label: string;
    onClick: () => void;
  };
}

// WebSocket message types
export interface WSMessage<T = any> {
  type: string;
  payload: T;
  timestamp: string;
}

export type WSEventType = 
  | 'tunnel_status'
  | 'node_status'
  | 'health_update'
  | 'carrier_switch'
  | 'autopilot_action'
  | 'cluster_update'
  | 'customer_update'
  | 'audit_log';