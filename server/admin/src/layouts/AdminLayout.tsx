import React from 'react';
import {
  ApiOutlined,
  DashboardOutlined,
  LogoutOutlined,
  MonitorOutlined,
  SafetyCertificateOutlined,
  SettingOutlined,
  ShoppingOutlined,
  UserOutlined,
} from '@ant-design/icons';
import { ProLayout, type MenuDataItem } from '@ant-design/pro-components';
import { Dropdown, Space, Switch, Tag } from 'antd';
import { Navigate, Outlet, useLocation, useNavigate } from 'react-router-dom';
import { adminRoutes, type AdminRouteConfig } from '@config/routes';
import { notify } from '@/utils/notify';
import {
  clearAdminSession,
  getAdminProfile,
  getAdminToken,
  isMockModeEnabled,
  setMockModeEnabled,
} from '@/services/authStorage';

const ICON_MAP: Record<string, React.ReactNode> = {
  dashboard: <DashboardOutlined />,
  user: <UserOutlined />,
  shopping: <ShoppingOutlined />,
  monitor: <MonitorOutlined />,
  api: <ApiOutlined />,
  setting: <SettingOutlined />,
  safety: <SafetyCertificateOutlined />,
};

function toMenuItems(routes: AdminRouteConfig[]): MenuDataItem[] {
  return routes
    .filter((r) => !r.hideInMenu)
    .map((r) => ({
      path: r.path,
      name: r.name,
      icon: r.iconKey ? ICON_MAP[r.iconKey] : undefined,
      children: r.routes ? toMenuItems(r.routes) : undefined,
    }));
}

export const AdminLayout: React.FC = () => {
  const location = useLocation();
  const navigate = useNavigate();
  const token = getAdminToken();
  const profile = getAdminProfile();
  const mockEnabled = isMockModeEnabled();

  if (!token) {
    const redirect = encodeURIComponent(location.pathname + location.search);
    return <Navigate to={`/login?redirect=${redirect}`} replace />;
  }

  const handleLogout = () => {
    clearAdminSession();
    navigate('/login', { replace: true });
  };

  const handleToggleMock = (checked: boolean) => {
    setMockModeEnabled(checked);
    notify.info(checked ? '已切换至本地 Mock 联调模式' : '已切换至真实服务端 API 模式');
    window.location.reload();
  };

  const menuData = toMenuItems(adminRoutes);

  return (
    <ProLayout
      title="熊掌柜运营后台"
      layout="mix"
      fixSiderbar
      siderWidth={228}
      location={{ pathname: location.pathname }}
      route={{ path: '/', routes: menuData }}
      menuItemRender={(item, dom) => (
        <a
          onClick={(e) => {
            e.preventDefault();
            if (item.path) {
              navigate(item.path);
            }
          }}
        >
          {dom}
        </a>
      )}
      actionsRender={() => [
        <Space key="mock-switch" size="small">
          {mockEnabled ? <Tag color="orange">Mock 联调</Tag> : <Tag color="green">Live API</Tag>}
          <Switch
            size="small"
            checked={mockEnabled}
            onChange={handleToggleMock}
            checkedChildren="Mock"
            unCheckedChildren="Live"
          />
        </Space>,
      ]}
      avatarProps={{
        icon: <UserOutlined />,
        size: 'small',
        title: profile?.username || 'admin',
        render: (_, dom) => (
          <Dropdown
            menu={{
              items: [
                {
                  key: 'role',
                  label: `角色: ${profile?.role || 'super_admin'}`,
                  disabled: true,
                },
                { type: 'divider' },
                {
                  key: 'logout',
                  icon: <LogoutOutlined />,
                  label: '退出登录',
                  onClick: handleLogout,
                },
              ],
            }}
          >
            {dom}
          </Dropdown>
        ),
      }}
    >
      <Outlet />
    </ProLayout>
  );
};
