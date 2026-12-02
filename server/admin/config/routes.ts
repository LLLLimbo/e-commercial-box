export interface AdminRouteConfig {
  path: string;
  name: string;
  iconKey?: string;
  hideInMenu?: boolean;
  routes?: AdminRouteConfig[];
}

export const adminRoutes: AdminRouteConfig[] = [
  {
    path: '/login',
    name: '管理员登录',
    hideInMenu: true,
  },
  {
    path: '/dashboard',
    name: '运营概览',
    iconKey: 'dashboard',
  },
  {
    path: '/users-group',
    name: '用户与账务',
    iconKey: 'user',
    routes: [
      {
        path: '/users',
        name: '用户管理',
      },
      {
        path: '/quota-ledger',
        name: '额度流水审计',
      },
    ],
  },
  {
    path: '/commerce-group',
    name: '商业化配置',
    iconKey: 'shopping',
    routes: [
      {
        path: '/packages',
        name: '套餐管理',
      },
      {
        path: '/redemption-codes',
        name: '兑换码管理',
      },
    ],
  },
  {
    path: '/runs',
    name: '生图任务监控',
    iconKey: 'monitor',
  },
  {
    path: '/ai-group',
    name: 'AI 引擎配置',
    iconKey: 'api',
    routes: [
      {
        path: '/providers',
        name: '供应商与路由池',
      },
      {
        path: '/prompts',
        name: '系统提示词管理',
      },
    ],
  },
  {
    path: '/ops-group',
    name: '运营与客户端',
    iconKey: 'setting',
    routes: [
      {
        path: '/announcements',
        name: '公告管理',
      },
      {
        path: '/releases',
        name: '双端版本发布',
      },
      {
        path: '/support-groups',
        name: '售后微信群配置',
      },
    ],
  },
  {
    path: '/audit-logs',
    name: '管理员审计日志',
    iconKey: 'safety',
  },
];
