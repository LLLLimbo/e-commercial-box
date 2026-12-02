import React from 'react';
import { App as AntdApp, ConfigProvider } from 'antd';
import zhCN from 'antd/locale/zh_CN';
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { beforeEach, describe, expect, it } from 'vitest';
import { DashboardPage } from '@/pages/DashboardPage';
import { LoginPage } from '@/pages/LoginPage';
import { PackagesPage } from '@/pages/PackagesPage';
import { PromptsPage } from '@/pages/PromptsPage';
import { ProvidersPage } from '@/pages/ProvidersPage';
import { RedemptionCodesPage } from '@/pages/RedemptionCodesPage';
import { SupportGroupsPage } from '@/pages/SupportGroupsPage';
import { UsersPage } from '@/pages/UsersPage';
import { clearAdminSession, getAdminToken, setMockModeEnabled } from '@/services/authStorage';

function renderWithProviders(ui: React.ReactElement, initialPath = '/') {
  return render(
    <ConfigProvider locale={zhCN} theme={{ token: { colorBgElevated: '#ffffff' } }}>
      <AntdApp>
        <MemoryRouter initialEntries={[initialPath]}>{ui}</MemoryRouter>
      </AntdApp>
    </ConfigProvider>,
  );
}

describe('Admin console core pages', () => {
  beforeEach(() => {
    clearAdminSession();
    setMockModeEnabled(true);
  });

  it('renders LoginPage and logs in via Mock mode', async () => {
    const user = userEvent.setup();
    renderWithProviders(<LoginPage />, '/login');

    expect(screen.getByText('熊掌柜Ozon工具箱')).toBeInTheDocument();
    await user.type(screen.getByPlaceholderText('管理员账号'), 'admin');
    await user.type(screen.getByPlaceholderText('登录密码'), 'pass1234');
    await user.click(screen.getByRole('button', { name: /登\s*录/ }));

    await waitFor(() => {
      expect(getAdminToken()).toContain('mock-admin-jwt-');
    });
  });

  it('renders DashboardPage 4 core metric cards, provider health, and 7-day trend', async () => {
    renderWithProviders(<DashboardPage />, '/dashboard');

    expect(await screen.findByText('今日新注册用户')).toBeInTheDocument();
    expect(screen.getByText('今日核销张数')).toBeInTheDocument();
    expect(screen.getByText('今日成功生图数')).toBeInTheDocument();
    expect(screen.getByText('活跃生图任务数')).toBeInTheDocument();
    expect(screen.getByText('主力 GPT-6-Luna')).toBeInTheDocument();
    expect(screen.getByRole('img', { name: /近7日/ })).toBeInTheDocument();
  });

  it('renders UsersPage and displays user phone + quota columns', async () => {
    renderWithProviders(<UsersPage />, '/users');

    expect(await screen.findByText('13800138001')).toBeInTheDocument();
    expect(screen.getAllByText('人工调账').length).toBeGreaterThanOrEqual(1);
  });

  it('renders PackagesPage and permanent package rows', async () => {
    renderWithProviders(<PackagesPage />, '/packages');

    expect(await screen.findByText('10元基础体验包')).toBeInTheDocument();
    expect(screen.getByText('30元上新热销包')).toBeInTheDocument();
  });

  it('renders ProvidersPage with llm_vision and image_gen channels', async () => {
    renderWithProviders(<ProvidersPage />, '/providers');

    expect(await screen.findByText('主力 GPT-6-Luna')).toBeInTheDocument();
    expect(screen.getByText('主力 GPT-Image-2.5-Flare')).toBeInTheDocument();
  });

  it('renders PromptsPage 7 templates and opens preview drawer', async () => {
    const user = userEvent.setup();
    renderWithProviders(<PromptsPage />, '/prompts');

    expect((await screen.findAllByText('Grounding · 事实锚定')).length).toBeGreaterThanOrEqual(1);
    expect(screen.getByText('Composition · 套装规则')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: /示例拼装预览/ }));
    expect(await screen.findByText('管理员专用 · 提示词拼装示例预览')).toBeInTheDocument();
  });

  it('renders RedemptionCodesPage batch and masked code tabs', async () => {
    const user = userEvent.setup();
    renderWithProviders(<RedemptionCodesPage />, '/redemption-codes');

    expect(await screen.findByText('淘宝10月第一批')).toBeInTheDocument();
    await user.click(screen.getByRole('tab', { name: '单码明细' }));
    expect(await screen.findByText('OZ7A-****-****-K9M2')).toBeInTheDocument();
  });

  it('renders SupportGroupsPage group list and QR preview', async () => {
    renderWithProviders(<SupportGroupsPage />, '/support-groups');

    expect((await screen.findAllByText('Ozon 卖家交流 1 群')).length).toBeGreaterThanOrEqual(1);
    expect(screen.getByText('桌面端侧边栏 & 弹窗效果预览')).toBeInTheDocument();
  });
});
