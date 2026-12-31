import { useState, useEffect, useCallback, useRef } from 'react';
import { message } from 'antd';
import {
  nodesApi, tunnelsApi, clustersApi, settingsApi, healthApi,
  xuiApi, plansApi, customersApi, auditApi, pathTestApi,
} from '@services/api';
import type {
  ClusterConfig, Settings, AutopilotConfig, Plan, Customer,
  CustomerTunnel, DownloadConfig, WebhookConfig, License
} from '@types';

// Generic data fetching hook
export function useFetch<T>(
  fetcher: () => Promise<{ data: { success: boolean; data?: T; message?: string } }>,
  deps: any[] = [],
  options?: { immediate?: boolean; onError?: (error: Error) => void }
) {
  const [data, setData] = useState<T | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const abortRef = useRef<AbortController | null>(null);

  const execute = useCallback(async () => {
    if (abortRef.current) abortRef.current.abort();
    abortRef.current = new AbortController();
    
    setLoading(true);
    setError(null);
    
    try {
      const response = await fetcher();
      if (response.data.success && response.data.data !== undefined) {
        setData(response.data.data);
      } else if (!response.data.success) {
        throw new Error(response.data.message || 'Request failed');
      }
    } catch (err: any) {
      if (err.name !== 'AbortError') {
        const errorMessage = err.message || 'خطای ناشناخته';
        setError(errorMessage);
        if (options?.onError) options.onError(err);
      }
    } finally {
      setLoading(false);
    }
  }, [fetcher, options]);

  useEffect(() => {
    if (options?.immediate === false) {
      setLoading(false);
      return;
    }
    execute();
    return () => abortRef.current?.abort();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, deps);

  const refetch = useCallback(() => {
    execute();
  }, [execute]);

  return { data, loading, error, refetch };
}

// Mutation hook
export function useMutation<TData, TVariables>(
  mutationFn: (variables: TVariables) => Promise<{ data: { success: boolean; data?: TData; message?: string } }>,
  options?: { onSuccess?: (data: TData) => void; onError?: (error: Error) => void; successMessage?: string }
) {
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const execute = useCallback(async (variables: TVariables) => {
    setLoading(true);
    setError(null);
    
    try {
      const response = await mutationFn(variables);
      if (response.data.success) {
        if (options?.successMessage) message.success(options.successMessage);
        options?.onSuccess?.(response.data.data!);
        return response.data.data;
      } else {
        throw new Error(response.data.message || 'Operation failed');
      }
    } catch (err: any) {
      const errorMessage = err.response?.data?.message || err.message || 'خطای ناشناخته';
      setError(errorMessage);
      message.error(errorMessage);
      options?.onError?.(err);
      throw err;
    } finally {
      setLoading(false);
    }
  }, [mutationFn, options]);

  return { execute, loading, error };
}

// ──────────────────────────────────────────────────────────────
// Specific data hooks
// ──────────────────────────────────────────────────────────────

export const useNodes = (autoRefetch = true) => {
  const { data, loading, error, refetch } = useFetch(
    () => nodesApi.list(),
    [],
    { immediate: autoRefetch }
  );
  return { nodes: data || [], loading, error, refetch };
};

export const useNode = (id: string | undefined) => {
  const { data, loading, error, refetch } = useFetch(
    () => nodesApi.get(id!),
    [id],
    { immediate: !!id }
  );
  return { node: data, loading, error, refetch };
};

export const useNodeHealth = (id: string | undefined) => {
  const { data, loading, error, refetch } = useFetch(
    () => nodesApi.getHealth(id!),
    [id],
    { immediate: !!id }
  );
  return { health: data, loading, error, refetch };
};

export const useTunnels = (autoRefetch = true) => {
  const { data, loading, error, refetch } = useFetch(
    () => tunnelsApi.list(),
    [],
    { immediate: autoRefetch }
  );
  return { tunnels: data || [], loading, error, refetch };
};

export const useTunnel = (id: string | undefined) => {
  const { data, loading, error, refetch } = useFetch(
    () => tunnelsApi.get(id!),
    [id],
    { immediate: !!id }
  );
  return { tunnel: data, loading, error, refetch };
};

export const useTunnelHealth = (id: string | undefined) => {
  const { data, loading, error, refetch } = useFetch(
    () => tunnelsApi.getHealth(id!),
    [id],
    { immediate: !!id }
  );
  return { health: data, loading, error, refetch };
};

export const useClusters = () => {
  const { data, loading, error, refetch } = useFetch(
    () => clustersApi.list(),
    []
  );
  return { clusters: data || [], loading, error, refetch };
};

export const useCluster = (id: string | undefined) => {
  const { data, loading, error, refetch } = useFetch(
    () => clustersApi.get(id!),
    [id],
    { immediate: !!id }
  );
  return { cluster: data, loading, error, refetch };
};

export const useSettings = () => {
  const { data, loading, error, refetch } = useFetch(
    () => settingsApi.get(),
    []
  );
  return { settings: data, loading, error, refetch };
};

export const useHubHealth = () => {
  const { data, loading, error, refetch } = useFetch(
    () => healthApi.getHubHealth(),
    []
  );
  return { health: data, loading, error, refetch };
};

export const useAllHealth = () => {
  const { data, loading, error, refetch } = useFetch(
    () => healthApi.getAllHealth(),
    []
  );
  return { health: data, loading, error, refetch };
};

export const useAutopilotConfig = (tunnelId: string | undefined) => {
  const { data, loading, error, refetch } = useFetch(
    () => tunnelsApi.getAutopilotConfig(tunnelId!),
    [tunnelId],
    { immediate: !!tunnelId }
  );
  return { config: data, loading, error, refetch };
};

export const useSwitchHistory = (tunnelId: string | undefined) => {
  const { data, loading, error, refetch } = useFetch(
    () => tunnelsApi.getSwitchHistory(tunnelId!),
    [tunnelId],
    { immediate: !!tunnelId }
  );
  return { history: data || [], loading, error, refetch };
};

export const useDownloadConfig = (tunnelId: string | undefined) => {
  const { data, loading, error, refetch } = useFetch(
    () => tunnelsApi.getDownloadConfig(tunnelId!),
    [tunnelId],
    { immediate: !!tunnelId }
  );
  return { config: data, loading, error, refetch };
};

export const usePlans = () => {
  const { data, loading, error, refetch } = useFetch(
    () => plansApi.list(),
    []
  );
  return { plans: data || [], loading, error, refetch };
};

export const useCustomers = (params?: { page?: number; page_size?: number; search?: string }) => {
  const { data, loading, error, refetch } = useFetch(
    () => customersApi.list(params),
    [JSON.stringify(params)]
  );
  return { 
    customers: data?.items || [], 
    pagination: data ? { total: data.total, page: data.page, pageSize: data.page_size } : null,
    loading, 
    error, 
    refetch 
  };
};

export const useCustomer = (id: string | undefined) => {
  const { data, loading, error, refetch } = useFetch(
    () => customersApi.get(id!),
    [id],
    { immediate: !!id }
  );
  return { customer: data, loading, error, refetch };
};

export const useCustomerTunnels = (id: string | undefined) => {
  const { data, loading, error, refetch } = useFetch(
    () => customersApi.getTunnels(id!),
    [id],
    { immediate: !!id }
  );
  return { tunnels: data || [], loading, error, refetch };
};

export const useXUIInbounds = () => {
  const { data, loading, error, refetch } = useFetch(
    () => xuiApi.listInbounds(),
    []
  );
  return { inbounds: data || [], loading, error, refetch };
};

export const useTunnelEngines = () => {
  const { data, loading, error, refetch } = useFetch(
    () => tunnelsApi.getEngines(),
    []
  );
  return { engines: data || [], loading, error, refetch };
};

export const useAuditLog = (params?: { page?: number; page_size?: number; user?: string; action?: string }) => {
  const { data, loading, error, refetch } = useFetch(
    () => auditApi.list(params),
    [JSON.stringify(params)]
  );
  return { 
    logs: data?.items || [], 
    pagination: data ? { total: data.total, page: data.page, pageSize: data.page_size } : null,
    loading, 
    error, 
    refetch 
  };
};

// ──────────────────────────────────────────────────────────────
// Mutation hooks
// ──────────────────────────────────────────────────────────────

export const useCreateNode = () => useMutation(
  (data: Parameters<typeof nodesApi.create>[0]) => nodesApi.create(data),
  { successMessage: 'سرور اضافه شد', onError: () => {} }
);

export const useUpdateNode = () => useMutation(
  ({ id, data }: { id: string; data: Parameters<typeof nodesApi.update>[1] }) => nodesApi.update(id, data),
  { successMessage: 'سرور بروزرسانی شد' }
);

export const useDeleteNode = () => useMutation(
  (id: string) => nodesApi.delete(id),
  { successMessage: 'سرور حذف شد' }
);

export const useCreateTunnel = () => useMutation(
  (data: Parameters<typeof tunnelsApi.create>[0]) => tunnelsApi.create(data),
  { successMessage: 'تونل ایجاد شد' }
);

export const useUpdateTunnel = () => useMutation(
  ({ id, data }: { id: string; data: Parameters<typeof tunnelsApi.update>[1] }) => tunnelsApi.update(id, data),
  { successMessage: 'تونل بروزرسانی شد' }
);

export const useDeleteTunnel = () => useMutation(
  (id: string) => tunnelsApi.delete(id),
  { successMessage: 'تونل حذف شد' }
);

export const useStartTunnel = () => useMutation(
  (id: string) => tunnelsApi.start(id),
  { successMessage: 'تونل آغاز شد' }
);

export const useStopTunnel = () => useMutation(
  (id: string) => tunnelsApi.stop(id),
  { successMessage: 'تونل متوقف شد' }
);

export const useRestartTunnel = () => useMutation(
  (id: string) => tunnelsApi.restart(id),
  { successMessage: 'تونل ری‌استارت شد' }
);

export const useUpdateAutopilotConfig = () => useMutation(
  ({ id, data }: { id: string; data: AutopilotConfig }) => tunnelsApi.updateAutopilotConfig(id, data),
  { successMessage: 'تنظیمات اتوپایلوت بروزرسانی شد' }
);

export const useSwitchCarrier = () => useMutation(
  ({ id, carrier }: { id: string; carrier: string }) => tunnelsApi.switchCarrier(id, carrier),
  { successMessage: 'حامل عوض شد' }
);

export const useUpdateDownloadConfig = () => useMutation(
  ({ id, data }: { id: string; data: DownloadConfig }) => tunnelsApi.updateDownloadConfig(id, data),
  { successMessage: 'تنظیمات دانلود مستقیم بروزرسانی شد' }
);

export const useSyncWithXUI = () => useMutation(
  (id: string) => tunnelsApi.syncWithXUI(id),
  { successMessage: 'همگام‌سازی با ۳x-ui انجام شد' }
);

export const useCreateCluster = () => useMutation(
  (data: Parameters<typeof clustersApi.create>[0]) => clustersApi.create(data),
  { successMessage: 'کلاستر ایجاد شد' }
);

export const useUpdateCluster = () => useMutation(
  ({ id, data }: { id: string; data: Partial<ClusterConfig> }) => clustersApi.update(id, data),
  { successMessage: 'کلاستر بروزرسانی شد' }
);

export const useDeleteCluster = () => useMutation(
  (id: string) => clustersApi.delete(id),
  { successMessage: 'کلاستر حذف شد' }
);

export const useUpdateSettings = () => useMutation(
  (data: Partial<Settings>) => settingsApi.update(data),
  { successMessage: 'تنظیمات ذخیره شد' }
);

export const useUpdateXUISettings = () => useMutation(
  (data: Parameters<typeof settingsApi.updateXUISettings>[0]) => settingsApi.updateXUISettings(data!),
  { successMessage: 'تنظیمات ۳x-ui ذخیره شد' }
);

export const useTestXUIConnection = () => useMutation(
  (data: Parameters<typeof settingsApi.testXUIConnection>[0]) => settingsApi.testXUIConnection(data!),
  { successMessage: 'اتصال به ۳x-ui برقرار است' }
);

export const useCreatePlan = () => useMutation(
  (data: Omit<Plan, 'id' | 'created_at' | 'updated_at'>) => plansApi.create(data),
  { successMessage: 'پلن ایجاد شد' }
);

export const useUpdatePlan = () => useMutation(
  ({ id, data }: { id: string; data: Partial<Plan> }) => plansApi.update(id, data),
  { successMessage: 'پلن بروزرسانی شد' }
);

export const useDeletePlan = () => useMutation(
  (id: string) => plansApi.delete(id),
  { successMessage: 'پلن حذف شد' }
);

export const useCreateCustomer = () => useMutation(
  (data: Omit<Customer, 'id' | 'created_at' | 'updated_at' | 'last_login_at'>) => customersApi.create(data),
  { successMessage: 'مشتری ایجاد شد' }
);

export const useUpdateCustomer = () => useMutation(
  ({ id, data }: { id: string; data: Partial<Customer> }) => customersApi.update(id, data),
  { successMessage: 'مشتری بروزرسانی شد' }
);

export const useDeleteCustomer = () => useMutation(
  (id: string) => customersApi.delete(id),
  { successMessage: 'مشتری حذف شد' }
);

export const useAddCustomerTunnel = () => useMutation(
  ({ id, data }: { id: string; data: Omit<CustomerTunnel, 'id' | 'created_at' | 'updated_at'> }) => customersApi.addTunnel(id, data),
  { successMessage: 'تونل به مشتری اضافه شد' }
);

export const useRenewCustomer = () => useMutation(
  ({ id, days }: { id: string; days: number }) => customersApi.renew(id, days),
  { successMessage: 'اشتراک تمدید شد' }
);

export const useBlockCustomer = () => useMutation(
  (id: string) => customersApi.block(id),
  { successMessage: 'مشتری مسدود شد' }
);

export const useUnblockCustomer = () => useMutation(
  (id: string) => customersApi.unblock(id),
  { successMessage: 'مشتری فعال شد' }
);

export const useRunPathTest = () => useMutation(
  (config: Parameters<typeof pathTestApi.run>[0]) => pathTestApi.run(config),
  { successMessage: 'تست مسیر انجام شد' }
);

export const useRunPathTestBetween = () => useMutation(
  ({ hubIP, nodeIP, config }: { hubIP: string; nodeIP: string; config?: Parameters<typeof pathTestApi.runBetween>[2] }) => 
    pathTestApi.runBetween(hubIP, nodeIP, config),
  { successMessage: 'تست مسیر بین سرورها انجام شد' }
);

export const useInstallViaSSH = () => useMutation(
  (data: Parameters<typeof nodesApi.installViaSSH>[0]) => nodesApi.installViaSSH(data),
  { successMessage: 'نصب از طریق SSH آغاز شد' }
);

export const useGenerateNodeToken = () => useMutation(
  (id: string) => nodesApi.generateToken(id),
  { successMessage: 'توکن جدید ایجاد شد' }
);

export const useUpdateTelegramSettings = () => useMutation(
  (data: NonNullable<Settings['telegram_bot']>) => settingsApi.updateTelegramSettings(data),
  { successMessage: 'تنظیمات تلگرام ذخیره شد' }
);

export const useTestTelegram = () => useMutation(
  (chatId: number) => settingsApi.testTelegram(chatId),
  { successMessage: 'پیام تست تلگرام ارسال شد' }
);

export const useUpdateWebhookSettings = () => useMutation(
  (data: WebhookConfig) => settingsApi.updateWebhookSettings(data),
  { successMessage: 'تنظیمات وب‌هوک ذخیره شد' }
);

export const useTestWebhook = () => useMutation<void, void>(
  () => settingsApi.testWebhook(),
  { successMessage: 'تست وب‌هوک انجام شد' }
);

export const useUpdateLicense = () => useMutation(
  (key: string) => settingsApi.updateLicense(key),
  { successMessage: 'لایسنس بروزرسانی شد' }
);

export const useXUI = () => {
  const createInbound = useMutation(
    (data: Parameters<typeof xuiApi.createInbound>[0]) => xuiApi.createInbound(data),
    { successMessage: 'اینباند ایجاد شد' }
  );
  const updateInbound = useMutation(
    ({ id, data }: { id: number; data: Parameters<typeof xuiApi.updateInbound>[1] }) => xuiApi.updateInbound(id, data),
    { successMessage: 'اینباند بروزرسانی شد' }
  );
  const deleteInbound = useMutation(
    (id: number) => xuiApi.deleteInbound(id),
    { successMessage: 'اینباند حذف شد' }
  );
  const addClient = useMutation(
    ({ inboundId, data }: { inboundId: number; data: Parameters<typeof xuiApi.addClient>[1] }) => xuiApi.addClient(inboundId, data),
    { successMessage: 'کلاینت اضافه شد' }
  );
  const updateClient = useMutation(
    ({ inboundId, clientId, data }: { inboundId: number; clientId: string; data: Parameters<typeof xuiApi.updateClient>[2] }) =>
      xuiApi.updateClient(inboundId, clientId, data),
    { successMessage: 'کلاینت بروزرسانی شد' }
  );
  const deleteClient = useMutation(
    ({ inboundId, clientId }: { inboundId: number; clientId: string }) => xuiApi.deleteClient(inboundId, clientId),
    { successMessage: 'کلاینت حذف شد' }
  );
  return {
    createInbound: createInbound.execute,
    updateInbound: updateInbound.execute,
    deleteInbound: deleteInbound.execute,
    addClient: addClient.execute,
    updateClient: updateClient.execute,
    deleteClient: deleteClient.execute,
  };
};

// Keep the License type imported for consumers relying on inferred hook types.
export type { License };