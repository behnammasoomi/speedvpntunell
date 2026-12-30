# SpeedVPN Tunnel Panel - Web UI

React 18 + TypeScript + Vite + Ant Design 5 frontend for SpeedVPN Tunnel Panel.

## Features

- **Dashboard** - Real-time health monitoring, tunnel/node status, quick actions
- **Nodes Management** - Add/edit/delete foreign servers, SSH installation, health monitoring
- **Tunnels Management** - Create/edit tunnels with 8 engine types, wizard-based creation
- **Clusters** - Failover, Load Balancing, Sticky, Least Latency, Least Connections
- **Path Test** - Benchmark all engines/covers between Iran hub and foreign nodes
- **3x-ui Integration** - Auto-create inbounds/clients, sync, direct download config
- **Settings** - General, 3x-ui, Telegram, Webhook, Security, License, Backup
- **Profile** - User profile, 2FA, password change, notifications
- **Customers** - Plans, subscriptions, tunnel assignment, traffic limits

## Tech Stack

- React 18.2
- TypeScript 5.3
- Vite 5.1
- Ant Design 5.14
- React Router 6.22
- Axios 1.6
- ECharts 5.5
- Day.js 1.11

## Project Structure

```
web/
├── src/
│   ├── components/
│   │   └── Layout/
│   │       ├── MainLayout.tsx
│   │       └── MainLayout.module.css
│   ├── hooks/
│   │   ├── useAuth.ts
│   │   ├── useData.ts
│   │   └── index.ts
│   ├── pages/
│   │   ├── Dashboard.tsx + Dashboard.module.css
│   │   ├── Nodes.tsx + Nodes.module.css
│   │   ├── Tunnels.tsx + Tunnels.module.css
│   │   ├── Clusters.tsx + Clusters.module.css
│   │   ├── PathTest.tsx + PathTest.module.css
│   │   ├── XUI.tsx + XUI.module.css
│   │   ├── Settings.tsx + Settings.module.css
│   │   ├── Customers.tsx + Customers.module.css
│   │   ├── Profile.tsx + Profile.module.css
│   │   ├── Login.tsx + Login.module.css
│   │   ├── NotFound.tsx + NotFound.module.css
│   │   └── index.ts
│   ├── services/
│   │   └── api.ts
│   ├── types/
│   │   └── index.ts
│   ├── utils/
│   │   └── format.ts
│   ├── App.tsx + App.module.css
│   ├── main.tsx
│   ├── index.css
│   └── vite-env.d.ts
├── index.html
├── package.json
├── tsconfig.json
├── tsconfig.node.json
├── vite.config.ts
└── README.md
```

## Development

```bash
# Install dependencies
cd web
npm install

# Start dev server (proxies API to localhost:8080)
npm run dev

# Build for production (outputs to ../internal/panel/static)
npm run build

# Preview production build
npm run preview

# Lint
npm run lint
```

## API Integration

The frontend communicates with the Go backend via REST API at `/api`:

- **Authentication**: `/api/auth/login`, `/api/auth/me`, `/api/auth/logout`
- **Settings**: `/api/settings`, `/api/settings/xui`, `/api/settings/telegram`, `/api/settings/webhook`, `/api/settings/license`
- **Nodes**: `/api/nodes`, `/api/nodes/:id`, `/api/nodes/:id/health`, `/api/nodes/install-ssh`
- **Tunnels**: `/api/tunnels`, `/api/tunnels/:id`, `/api/tunnels/:id/health`, `/api/tunnels/:id/autopilot`, `/api/tunnels/:id/download`, `/api/tunnels/:id/sync-xui`
- **Clusters**: `/api/clusters`, `/api/clusters/:id`
- **Path Test**: `/api/path-test`, `/api/path-test/between`
- **3x-ui**: `/api/xui/inbounds`, `/api/xui/inbounds/:id/clients`
- **Plans/Customers**: `/api/plans`, `/api/customers`
- **Health**: `/api/health/hub`, `/api/health/all`
- **Audit**: `/api/audit`

## WebSocket

Real-time updates via WebSocket at `/ws`:

- `tunnel_status` - Tunnel status changes
- `node_status` - Node online/offline
- `carrier_switch` - Autopilot carrier switches
- `autopilot_action` - Autopilot actions
- `health_update` - Health metrics updates

## Build Output

Production build outputs to `../internal/panel/static/` for embedding in Go binary.

## Environment Variables

Create `.env.local` for local development:

```env
VITE_API_BASE=/api
VITE_WS_URL=ws://localhost:8080/ws
```

## RTL Support

Full RTL (Persian) support with Vazirmatn font and Ant Design RTL locale.

## License

Proprietary - SpeedVPN Tunnel Panel