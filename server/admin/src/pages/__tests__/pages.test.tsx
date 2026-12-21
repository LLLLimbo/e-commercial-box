import React from 'react';
import { App as AntdApp, ConfigProvider } from 'antd';
import zhCN from 'antd/locale/zh_CN';
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router-dom';
import { beforeEach, describe, expect, it } from 'vitest';
import { DashboardPage } from '@/pages/DashboardPage';
import { LoginPage } from '@/pages/LoginPage';
import { PackagesPage } from '@/pages/PackagesPage';
import { PromptsPage } from '@/pages/PromptsPage';
import { ProvidersPage } from '@/pages/ProvidersPage';
import { RedemptionCodesPage } from '@/pages/RedemptionCodesPage';
import { ReleasesPage } from '@/pages/ReleasesPage';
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

  it('renders ReleasesPage summary cards and toggles published/draft status', async () => {
    const user = userEvent.setup();
    renderWithProviders(<ReleasesPage />, '/releases');

    expect(await screen.findByText('Windows (x64)')).toBeInTheDocument();
    expect(screen.getByText('macOS (Apple Silicon)')).toBeInTheDocument();
    expect(screen.getByText('macOS (Intel)')).toBeInTheDocument();
    expect(await screen.findByText('v1.0.1')).toBeInTheDocument();
    expect(screen.getByText('暂无已发布版本')).toBeInTheDocument();

    const withdrawBtns = await screen.findAllByRole('button', { name: '撤回草稿' });
    await user.click(withdrawBtns[0]);
    await waitFor(() => {
      expect(screen.getAllByRole('button', { name: '立即发布' })).toHaveLength(2);
    });

    const publishBtns = screen.getAllByRole('button', { name: '立即发布' });
    await user.click(publishBtns[0]);
    await waitFor(() => {
      expect(screen.getAllByRole('button', { name: '撤回草稿' })).toHaveLength(2);
    });
  }, 15000);

  it('keeps the native package and signature tied to the selected target', async () => {
    const user = userEvent.setup();
    renderWithProviders(<ReleasesPage />, '/releases');
    await user.click(await screen.findByRole('button', { name: /新增版本元数据/ }));
    await user.click(await screen.findByText('Tauri · Windows (x64)'));
    await user.click(await screen.findByText('GPUI · macOS (Apple Silicon)'));
    expect(await screen.findByText(/支持 .pkg/)).toBeInTheDocument();
    expect(screen.getByText(/GPUI Minisign/)).toBeInTheDocument();
    const key = screen.getByPlaceholderText('assets/releases/gpui-macos-aarch64/1.0.0/...');
    await user.type(key, 'sample.pkg');
    const dialog = within(screen.getByRole('dialog'));
    await user.click(dialog.getByText('GPUI · macOS (Apple Silicon)'));
    await user.click(await screen.findByText('GPUI · Windows (x64)'));
    expect(screen.getByPlaceholderText('assets/releases/gpui-windows-x86_64/1.0.0/...')).toHaveValue('');
  }, 15000);

  it('prefills the selected release channel for a new draft', async () => {
    const user = userEvent.setup();
    renderWithProviders(<ReleasesPage />, '/releases');
    await user.click(await screen.findByText('全部平台'));
    await user.click(await screen.findByText('GPUI · macOS (Intel)'));
    await user.click(screen.getByRole('button', { name: /新增版本元数据/ }));
    const dialog = within(await screen.findByRole('dialog'));
    expect(await dialog.findByPlaceholderText('assets/releases/gpui-macos-x86_64/1.0.0/...')).toBeInTheDocument();
  }, 15000);

  it('opens check-update simulator modal on ReleasesPage', async () => {
    const user = userEvent.setup();
    renderWithProviders(<ReleasesPage />, '/releases');

    await screen.findByText('v1.0.1');
    await user.click(screen.getByRole('button', { name: /测试更新检测/ }));
    expect(
      await screen.findByText('测试客户端更新检测'),
    ).toBeInTheDocument();
    expect(screen.getByText('gpui-windows-x86_64')).toBeInTheDocument();
    expect(screen.getByText('gpui-macos-aarch64')).toBeInTheDocument();
    expect(screen.getByText('gpui-macos-x86_64')).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: /执行检测模拟/ }));
    expect(await screen.findByText('触发 426 强制升级')).toBeInTheDocument();
  }, 15000);

  it('opens download verify modal on ReleasesPage', async () => {
    const user = userEvent.setup();
    renderWithProviders(<ReleasesPage />, '/releases');

    const verifyBtns = await screen.findAllByRole('button', { name: '校验/下载包' });
    await user.click(verifyBtns[0]);
    expect(await screen.findByText('对象存在且可读')).toBeInTheDocument();
  }, 15000);

  it('opens upload/.sig modal and imports .sig signature on ReleasesPage', async () => {
    const user = userEvent.setup();
    renderWithProviders(<ReleasesPage />, '/releases');

    await screen.findByText('v1.0.1');
    await user.click(screen.getByRole('button', { name: /新增版本元数据/ }));
    expect(await screen.findByText('新增双端发布版本')).toBeInTheDocument();
    expect(screen.getByText(/导入 \.sig 文件/)).toBeInTheDocument();

    const sigInput = document.querySelector('input[type="file"][accept=".sig,.txt"]') as HTMLInputElement;
    expect(sigInput).not.toBeNull();
    const sigFile = new File(['minisign-test-signature-value'], 'app.sig', { type: 'text/plain' });
    await user.upload(sigInput, sigFile);

    await waitFor(() => {
      const sigTextarea = screen.getByPlaceholderText(/草稿状态可选/) as HTMLTextAreaElement;
      expect(sigTextarea.value).toBe('minisign-test-signature-value');
    });
  }, 15000);
});
