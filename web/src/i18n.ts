import i18n from 'i18next';
import { initReactI18next } from 'react-i18next';

const resources = {
  fa: {
    translation: {
      dashboard: 'داشبورد',
      dashboard_subtitle: 'نمای کلی وضعیت تونل‌ها، سرورها و کلاسترها',
      new_tunnel: 'تونل جدید',
      refresh: 'بروزرسانی',
      total_tunnels: 'کل تونل‌ها',
      running_tunnels: 'تونل‌های فعال',
      running: 'در حال اجرا',
      nodes: 'سرورها',
      clusters: 'کلاسترها',
      hub_health: 'سلامت سرور هاب',
      cpu_usage: 'مصرف CPU',
      memory_usage: 'مصرف حافظه',
      disk_usage: 'مصرف دیسک',
      load_average: 'میانگین بار',
      uptime: 'مدت روشن بودن',
      total_memory: 'حافظه کل',
      health_data_unavailable: 'اطلاعات سلامت در دسترس نیست',
      quick_actions: 'عملیات سریع',
      create_new_tunnel: 'ساخت تونل جدید',
      add_new_node: 'افزودن سرور جدید',
      create_cluster: 'ساخت کلاستر',
      run_path_test: 'تست مسیر',
      settings: 'تنظیمات',
      tunnel_status_overview: 'وضعیت تونل‌ها',
      no_tunnels_yet: 'هنوز تونلی ثبت نشده است',
      create_first_tunnel: 'ساخت اولین تونل',
      engine: 'موتور',
      port: 'پورت',
      target: 'مقصد',
      latency: 'تاخیر',
      details: 'جزئیات',
      start: 'شروع',
      stop: 'توقف',
      node_status: 'وضعیت سرورها',
      no_nodes_yet: 'هنوز سروری ثبت نشده است',
      add_first_node: 'افزودن اولین سرور',
      online: 'آنلاین',
      offline: 'آفلاین',
      ip: 'آی‌پی',
      region: 'منطقه',
      provider: 'ارائه‌دهنده',
      cpu: 'پردازنده',
      memory: 'حافظه',
    },
  },
};

i18n.use(initReactI18next).init({
  resources,
  lng: 'fa',
  fallbackLng: 'fa',
  interpolation: { escapeValue: false },
  returnNull: false,
});

export default i18n;
