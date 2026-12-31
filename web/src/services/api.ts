import axios, { AxiosInstance, AxiosError, InternalAxiosRequestConfig } from 'axios';
import type {
  Settings, Node, Tunnel, TunnelHealth, NodeHealth,
  AutopilotConfig, CarrierSwitchEvent, ClusterConfig, ClusterNode,
  PathTestConfig, PathTestResultSummary, DownloadConfig,
  Plan, Customer, CustomerTunnel, XUIInbound, XUIClient,
  AuditEntry, ApplyRequest, SetupBundle, AgentStatus,
  APIResponse, PaginatedResponse, WebhookConfig, License,
  Metrics, EngineType, TunnelProtocol, ClusterStrategy, TunnelEngineInfo,
} from '@types';

export type {
  Settings, Node, Tunnel, TunnelHealth, NodeHealth,
  AutopilotConfig, CarrierSwitchEvent, ClusterConfig, ClusterNode,
  PathTestConfig, PathTestResultSummary, DownloadConfig,
  Plan, Customer, CustomerTunnel, XUIInbound, XUIClient,
  AuditEntry, ApplyRequest, SetupBundle, AgentStatus,
  APIResponse, PaginatedResponse, WebhookConfig, License,
  Metrics, EngineType, TunnelProtocol, ClusterStrategy, TunnelEngineInfo,
};

const API_BASE = '/api';

// Create axios instance
const api: AxiosInstance = axios.create({
  baseURL: API_BASE,
  timeout: 30000,
  headers: {
    'Content-Type': 'application/json',
  },
});

// Request interceptor for auth
api.interceptors.request.use(
  (config: InternalAxiosRequestConfig) => {
    const token = localStorage.getItem('auth_token');
    if (token) {
      config.headers.Authorization = `Bearer ${token}`;
    }
    return config;
  },
  (error) => Promise.reject(error)
);

// Response interceptor for error handling
api.interceptors.response.use(
  (response) => response,
  (error: AxiosError) => {
    if (error.response?.status === 401) {
      localStorage.removeItem('auth_token');
      window.location.href = '/login';
    }
    return Promise.reject(error);
  }
);

// ──────────────────────────────────────────────────────────────
// Auth
// ──────────────────────────────────────────────────────────────

export interface LoginRequest {
  username: string;
  password: string;
  totp?: string;
}

export interface LoginResponse {
  token: string;
  user: {
    username: string;
    role: string;
    totp_enabled: boolean;
  };
}

export const authApi = {
  login: (data: LoginRequest) => 
    api.post<APIResponse<LoginResponse>>('/auth/login', data),
  
  logout: () => 
    api.post<APIResponse<void>>('/auth/logout'),
  
  me: () => 
    api.get<APIResponse<{ username: string; role: string; totp_enabled: boolean }>>('/auth/me'),
  
  changePassword: (oldPassword: string, newPassword: string) => 
    api.post<APIResponse<void>>('/auth/change-password', { old_password: oldPassword, new_password: newPassword }),
  
  setupTOTP: () => 
    api.post<APIResponse<{ secret: string; qr_code: string }>>('/auth/totp/setup'),
  
  verifyTOTP: (code: string) => 
    api.post<APIResponse<void>>('/auth/totp/verify', { code }),
  
  disableTOTP: () => 
    api.post<APIResponse<void>>('/auth/totp/disable'),
};

// ──────────────────────────────────────────────────────────────
// Settings
// ──────────────────────────────────────────────────────────────

export const settingsApi = {
  get: () => 
    api.get<APIResponse<Settings>>('/settings'),
  
  update: (data: Partial<Settings>) => 
    api.patch<APIResponse<Settings>>('/settings', data),
  
  getXUISettings: () => 
    api.get<APIResponse<Settings['xui_settings']>>('/settings/xui'),
  
  updateXUISettings: (data: Settings['xui_settings']) => 
    api.patch<APIResponse<Settings['xui_settings']>>('/settings/xui', data),
  
  testXUIConnection: (data: Settings['xui_settings']) => 
    api.post<APIResponse<{ success: boolean; message: string }>>('/settings/xui/test', data),
  
  getTelegramSettings: () => 
    api.get<APIResponse<Settings['telegram_bot']>>('/settings/telegram'),
  
  updateTelegramSettings: (data: Settings['telegram_bot']) => 
    api.patch<APIResponse<Settings['telegram_bot']>>('/settings/telegram', data),
  
  testTelegram: (chatId: number) => 
    api.post<APIResponse<void>>('/settings/telegram/test', { chat_id: chatId }),
  
  getWebhookSettings: () => 
    api.get<APIResponse<WebhookConfig>>('/settings/webhook'),
  
  updateWebhookSettings: (data: WebhookConfig) => 
    api.patch<APIResponse<WebhookConfig>>('/settings/webhook', data),
  
  testWebhook: () => 
    api.post<APIResponse<void>>('/settings/webhook/test'),
  
  getLicense: () => 
    api.get<APIResponse<License>>('/settings/license'),
  
  updateLicense: (key: string) => 
    api.post<APIResponse<License>>('/settings/license', { key }),
  
  backup: (password: string) => 
    api.post<APIResponse<{ file: string }>>('/backup/export', { password }),
  
  restore: (file: string, password: string) => 
    api.post<APIResponse<void>>('/backup/import', { file, password }),
  
  listBackups: () => 
    api.get<APIResponse<string[]>>('/backup/list'),
};

// ──────────────────────────────────────────────────────────────
// Nodes
// ──────────────────────────────────────────────────────────────

export interface CreateNodeRequest {
  name: string;
  public_ip: string;
  region?: string;
  provider?: string;
  agent_url?: string;
}

export const nodesApi = {
  list: () => 
    api.get<APIResponse<Node[]>>('/nodes'),
  
  get: (id: string) => 
    api.get<APIResponse<Node>>(`/nodes/${id}`),
  
  create: (data: CreateNodeRequest) => 
    api.post<APIResponse<Node>>('/nodes', data),
  
  update: (id: string, data: Partial<Node>) => 
    api.patch<APIResponse<Node>>(`/nodes/${id}`, data),
  
  delete: (id: string) => 
    api.delete<APIResponse<void>>(`/nodes/${id}`),
  
  enable: (id: string) => 
    api.post<APIResponse<Node>>(`/nodes/${id}/enable`),
  
  disable: (id: string) => 
    api.post<APIResponse<Node>>(`/nodes/${id}/disable`),
  
  getHealth: (id: string) => 
    api.get<APIResponse<NodeHealth>>(`/nodes/${id}/health`),
  
  getMetrics: (id: string) => 
    api.get<APIResponse<Metrics>>(`/nodes/${id}/metrics`),
  
  // SSH Install
  installViaSSH: (data: { host: string; port: number; user: string; password?: string; key_path?: string; node_name: string }) => 
    api.post<APIResponse<Node>>('/nodes/install-ssh', data),
  
  // Agent token management
  generateToken: (id: string) => 
    api.post<APIResponse<{ token: string }>>(`/nodes/${id}/token`),
  
  // Path test
  pathTest: (id: string, config: PathTestConfig) => 
    api.post<APIResponse<PathTestResultSummary>>(`/nodes/${id}/path-test`, config),
};

// ──────────────────────────────────────────────────────────────
// Tunnels
// ──────────────────────────────────────────────────────────────

export interface CreateTunnelRequest {
  name: string;
  node_id: string;
  engine: EngineType;
  protocol: TunnelProtocol;
  public_port: number;
  target_host?: string;
  target_port?: number;
  engine_config?: Record<string, any>;
  auto_start?: boolean;
  auto_restart?: boolean;
}

export const tunnelsApi = {
  list: () => 
    api.get<APIResponse<Tunnel[]>>('/tunnels'),
  
  get: (id: string) => 
    api.get<APIResponse<Tunnel>>(`/tunnels/${id}`),
  
  create: (data: CreateTunnelRequest) => 
    api.post<APIResponse<Tunnel>>('/tunnels', data),
  
  update: (id: string, data: Partial<Tunnel>) => 
    api.patch<APIResponse<Tunnel>>(`/tunnels/${id}`, data),
  
  delete: (id: string) => 
    api.delete<APIResponse<void>>(`/tunnels/${id}`),
  
  start: (id: string) => 
    api.post<APIResponse<Tunnel>>(`/tunnels/${id}/start`),
  
  stop: (id: string) => 
    api.post<APIResponse<Tunnel>>(`/tunnels/${id}/stop`),
  
  restart: (id: string) => 
    api.post<APIResponse<Tunnel>>(`/tunnels/${id}/restart`),
  
  getHealth: (id: string) => 
    api.get<APIResponse<TunnelHealth>>(`/tunnels/${id}/health`),
  
  getEngines: () => 
    api.get<APIResponse<TunnelEngineInfo[]>>('/tunnels/engines'),
  
  // Autopilot
  getAutopilotConfig: (id: string) => 
    api.get<APIResponse<AutopilotConfig>>(`/tunnels/${id}/autopilot`),
  
  updateAutopilotConfig: (id: string, data: AutopilotConfig) => 
    api.patch<APIResponse<AutopilotConfig>>(`/tunnels/${id}/autopilot`, data),
  
  getSwitchHistory: (id: string) => 
    api.get<APIResponse<CarrierSwitchEvent[]>>(`/tunnels/${id}/switch-history`),
  
  // Manual carrier switch
  switchCarrier: (id: string, carrier: string) => 
    api.post<APIResponse<Tunnel>>(`/tunnels/${id}/switch-carrier`, { carrier }),
  
  // Direct download config
  getDownloadConfig: (id: string) => 
    api.get<APIResponse<DownloadConfig>>(`/tunnels/${id}/download`),
  
  updateDownloadConfig: (id: string, data: DownloadConfig) => 
    api.patch<APIResponse<DownloadConfig>>(`/tunnels/${id}/download`, data),
  
  // Generate share link
  generateShareLink: (id: string) => 
    api.post<APIResponse<{ link: string }>>(`/tunnels/${id}/share-link`),
  
  // 3x-ui integration
  syncWithXUI: (id: string) => 
    api.post<APIResponse<{ inbound_id: number }>>(`/tunnels/${id}/sync-xui`),
};

// ──────────────────────────────────────────────────────────────
// Clusters
// ──────────────────────────────────────────────────────────────

export interface CreateClusterRequest {
  name: string;
  strategy: ClusterStrategy;
  hub_port: number;
  enabled: boolean;
  max_concurrent: number;
  sticky_timeout_sec: number;
  health_check_sec: number;
  nodes: Omit<ClusterNode, 'latency_ms' | 'online' | 'last_check_at'>[];
}

export const clustersApi = {
  list: () => 
    api.get<APIResponse<ClusterConfig[]>>('/clusters'),
  
  get: (id: string) => 
    api.get<APIResponse<ClusterConfig>>(`/clusters/${id}`),
  
  create: (data: CreateClusterRequest) => 
    api.post<APIResponse<ClusterConfig>>('/clusters', data),
  
  update: (id: string, data: Partial<ClusterConfig>) => 
    api.patch<APIResponse<ClusterConfig>>(`/clusters/${id}`, data),
  
  delete: (id: string) => 
    api.delete<APIResponse<void>>(`/clusters/${id}`),
  
  enable: (id: string) => 
    api.post<APIResponse<ClusterConfig>>(`/clusters/${id}/enable`),
  
  disable: (id: string) => 
    api.post<APIResponse<ClusterConfig>>(`/clusters/${id}/disable`),
  
  getStatus: (id: string) => 
    api.get<APIResponse<{ nodes: ClusterNode[] }>>(`/clusters/${id}/status`),
};

// ──────────────────────────────────────────────────────────────
// Path Test / Benchmark
// ──────────────────────────────────────────────────────────────

export const pathTestApi = {
  run: (config: PathTestConfig) => 
    api.post<APIResponse<PathTestResultSummary>>('/path-test', config),
  
  runBetween: (hubIP: string, nodeIP: string, config?: Partial<PathTestConfig>) => 
    api.post<APIResponse<PathTestResultSummary>>('/path-test/between', { hub_ip: hubIP, node_ip: nodeIP, ...config }),
  
  getHistory: () => 
    api.get<APIResponse<PathTestResultSummary[]>>('/path-test/history'),
  
  getRecommendation: (hubIP: string, nodeIP: string) => 
    api.get<APIResponse<{ best_carrier: string; reason: string }>>(`/path-test/recommend`, { params: { hub_ip: hubIP, node_ip: nodeIP } }),
};

// ──────────────────────────────────────────────────────────────
// 3x-ui Integration
// ──────────────────────────────────────────────────────────────

export const xuiApi = {
  listInbounds: () => 
    api.get<APIResponse<XUIInbound[]>>('/xui/inbounds'),
  
  getInbound: (id: number) => 
    api.get<APIResponse<XUIInbound>>(`/xui/inbounds/${id}`),
  
  createInbound: (data: Partial<XUIInbound>) => 
    api.post<APIResponse<XUIInbound>>('/xui/inbounds', data),
  
  updateInbound: (id: number, data: Partial<XUIInbound>) => 
    api.patch<APIResponse<XUIInbound>>(`/xui/inbounds/${id}`, data),
  
  deleteInbound: (id: number) => 
    api.delete<APIResponse<void>>(`/xui/inbounds/${id}`),
  
  // Client management
  listClients: (inboundId: number) => 
    api.get<APIResponse<XUIClient[]>>(`/xui/inbounds/${inboundId}/clients`),
  
  addClient: (inboundId: number, client: Partial<XUIClient>) => 
    api.post<APIResponse<XUIClient>>(`/xui/inbounds/${inboundId}/clients`, client),
  
  updateClient: (inboundId: number, clientId: string, client: Partial<XUIClient>) => 
    api.patch<APIResponse<XUIClient>>(`/xui/inbounds/${inboundId}/clients/${clientId}`, client),
  
  deleteClient: (inboundId: number, clientId: string) => 
    api.delete<APIResponse<void>>(`/xui/inbounds/${inboundId}/clients/${clientId}`),
  
  getClient: (inboundId: number, email: string) => 
    api.get<APIResponse<XUIClient>>(`/xui/inbounds/${inboundId}/clients/${email}`),
  
  // Traffic stats
  getInboundStats: (inboundId: number) => 
    api.get<APIResponse<{ total: number; uplink: number; downlink: number }>>(`/xui/inbounds/${inboundId}/stats`),
  
  getSystemStats: () => 
    api.get<APIResponse<Record<string, any>>>('/xui/stats'),
  
  // Auto-create for tunnel
  createTunnelInbound: (data: { port: number; remark: string; domain: string; path: string; download_config?: DownloadConfig; reality_config?: any }) => 
    api.post<APIResponse<XUIInbound>>('/xui/create-tunnel-inbound', data),
};

// ──────────────────────────────────────────────────────────────
// Plans & Customers (Pro)
// ──────────────────────────────────────────────────────────────

export const plansApi = {
  list: () => 
    api.get<APIResponse<Plan[]>>('/plans'),
  
  get: (id: string) => 
    api.get<APIResponse<Plan>>(`/plans/${id}`),
  
  create: (data: Omit<Plan, 'id' | 'created_at' | 'updated_at'>) => 
    api.post<APIResponse<Plan>>('/plans', data),
  
  update: (id: string, data: Partial<Plan>) => 
    api.patch<APIResponse<Plan>>(`/plans/${id}`, data),
  
  delete: (id: string) => 
    api.delete<APIResponse<void>>(`/plans/${id}`),
};

export const customersApi = {
  list: (params?: { page?: number; page_size?: number; search?: string }) => 
    api.get<APIResponse<PaginatedResponse<Customer>>>('/customers', { params }),
  
  get: (id: string) => 
    api.get<APIResponse<Customer>>(`/customers/${id}`),
  
  create: (data: Omit<Customer, 'id' | 'created_at' | 'updated_at' | 'last_login_at'>) => 
    api.post<APIResponse<Customer>>('/customers', data),
  
  update: (id: string, data: Partial<Customer>) => 
    api.patch<APIResponse<Customer>>(`/customers/${id}`, data),
  
  delete: (id: string) => 
    api.delete<APIResponse<void>>(`/customers/${id}`),
  
  getTunnels: (id: string) => 
    api.get<APIResponse<CustomerTunnel[]>>(`/customers/${id}/tunnels`),
  
  addTunnel: (id: string, data: Omit<CustomerTunnel, 'id' | 'created_at' | 'updated_at'>) => 
    api.post<APIResponse<CustomerTunnel>>(`/customers/${id}/tunnels`, data),
  
  removeTunnel: (id: string, tunnelId: string) => 
    api.delete<APIResponse<void>>(`/customers/${id}/tunnels/${tunnelId}`),
  
  getSubLink: (id: string) => 
    api.get<APIResponse<{ sub_url: string }>>(`/customers/${id}/sub-link`),
  
  renew: (id: string, days: number) => 
    api.post<APIResponse<Customer>>(`/customers/${id}/renew`, { days }),
  
  block: (id: string) => 
    api.post<APIResponse<Customer>>(`/customers/${id}/block`),
  
  unblock: (id: string) => 
    api.post<APIResponse<Customer>>(`/customers/${id}/unblock`),
};

// ──────────────────────────────────────────────────────────────
// Audit Log
// ──────────────────────────────────────────────────────────────

export const auditApi = {
  list: (params?: { page?: number; page_size?: number; user?: string; action?: string; from?: string; to?: string }) => 
    api.get<APIResponse<PaginatedResponse<AuditEntry>>>('/audit', { params }),
  
  export: (params?: { from?: string; to?: string }) => 
    api.get('/audit/export', { params, responseType: 'blob' }),
};

// ──────────────────────────────────────────────────────────────
// Health / System
// ──────────────────────────────────────────────────────────────

export const healthApi = {
  getHubHealth: () => 
    api.get<APIResponse<Metrics>>('/health/hub'),
  
  getAllHealth: () => 
    api.get<APIResponse<{ hub: Metrics; nodes: NodeHealth[] }>>('/health/all'),
  
  getSystemInfo: () => 
    api.get<APIResponse<{ version: string; uptime: number; go_version: string }>>('/health/system'),
};

// ──────────────────────────────────────────────────────────────
// WebSocket
// ──────────────────────────────────────────────────────────────

export type WSEventHandler = (data: any) => void;

export class WSClient {
  private ws: WebSocket | null = null;
  private handlers: Map<string, Set<WSEventHandler>> = new Map();
  private reconnectAttempts = 0;
  private maxReconnectAttempts = 5;
  private reconnectDelay = 1000;
  private url: string;

  constructor(url: string = '') {
    this.url = url || `${window.location.protocol === 'https:' ? 'wss:' : 'ws:'}//${window.location.host}/ws`;
  }

  connect(): Promise<void> {
    return new Promise((resolve, reject) => {
      try {
        this.ws = new WebSocket(this.url);
        
        this.ws.onopen = () => {
          this.reconnectAttempts = 0;
          console.log('WebSocket connected');
          resolve();
        };
        
        this.ws.onmessage = (event) => {
          try {
            const msg = JSON.parse(event.data);
            this.emit(msg.type, msg.payload);
          } catch (e) {
            console.error('WS parse error:', e);
          }
        };
        
        this.ws.onclose = () => {
          console.log('WebSocket disconnected');
          this.attemptReconnect();
        };
        
        this.ws.onerror = (error) => {
          console.error('WebSocket error:', error);
          reject(error);
        };
      } catch (e) {
        reject(e);
      }
    });
  }

  private attemptReconnect() {
    if (this.reconnectAttempts < this.maxReconnectAttempts) {
      this.reconnectAttempts++;
      setTimeout(() => this.connect(), this.reconnectDelay * this.reconnectAttempts);
    }
  }

  disconnect() {
    this.ws?.close();
    this.ws = null;
  }

  on(event: string, handler: WSEventHandler) {
    if (!this.handlers.has(event)) {
      this.handlers.set(event, new Set());
    }
    this.handlers.get(event)!.add(handler);
  }

  off(event: string, handler: WSEventHandler) {
    this.handlers.get(event)?.delete(handler);
  }

  private emit(event: string, data: any) {
    this.handlers.get(event)?.forEach(handler => handler(data));
  }

  send(type: string, payload: any) {
    this.ws?.send(JSON.stringify({ type, payload }));
  }
}

// Singleton instance
export const wsClient = new WSClient();

export default api;