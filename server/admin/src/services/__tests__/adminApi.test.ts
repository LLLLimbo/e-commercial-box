import { beforeEach, describe, expect, it, vi } from 'vitest';
import { createHttpAdminApi } from '@/services/adminApi';
import { clearAdminSession, getAdminToken, setAdminSession } from '@/services/authStorage';
import { AdminApiError, AdminHttpClient } from '@/services/httpClient';
import { mockAdminStore } from '@/services/mockAdminApi';

describe('AdminHttpClient & adminApi', () => {
  beforeEach(() => {
    clearAdminSession();
    vi.restoreAllMocks();
  });

  it('injects Bearer token and unwraps unified API envelope', async () => {
    setAdminSession('test-jwt-token', { id: 'adm-1', username: 'root', role: 'super_admin' });
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          code: 'OK',
          message: 'success',
          data: { todayNewUsers: 42 },
          requestId: 'req_1',
        }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      ),
    );

    const client = new AdminHttpClient({
      fetchImpl: fetchMock,
      notifyError: vi.fn(),
      onUnauthorized: vi.fn(),
    });
    const api = createHttpAdminApi(client);

    const stats = await api.getDashboardStats();
    expect(stats.todayNewUsers).toBe(42);
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [, init] = fetchMock.mock.calls[0];
    const headers = init?.headers as Headers;
    expect(headers.get('Authorization')).toBe('Bearer test-jwt-token');
  });

  it('skips Authorization header on login', async () => {
    setAdminSession('stale-token', { id: 'adm-1', username: 'root', role: 'super_admin' });
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(
        JSON.stringify({
          code: 'OK',
          message: 'success',
          data: { accessToken: 'new-token', admin: { id: 'adm-1', username: 'root', role: 'super_admin' } },
          requestId: 'req_login',
        }),
        { status: 200, headers: { 'Content-Type': 'application/json' } },
      ),
    );

    const api = createHttpAdminApi(
      new AdminHttpClient({ fetchImpl: fetchMock, notifyError: vi.fn(), onUnauthorized: vi.fn() }),
    );
    const res = await api.login({ username: 'root', password: 'secret' });
    expect(res.accessToken).toBe('new-token');
    const [, init] = fetchMock.mock.calls[0];
    const headers = init?.headers as Headers;
    expect(headers.get('Authorization')).toBeNull();
  });

  it('clears session and invokes onUnauthorized on 401', async () => {
    setAdminSession('expired-token', { id: 'adm-1', username: 'root', role: 'super_admin' });
    const onUnauthorized = vi.fn();
    const notifyError = vi.fn();
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ code: 'UNAUTHORIZED', message: 'token expired' }), { status: 401 }),
    );

    const api = createHttpAdminApi(
      new AdminHttpClient({ fetchImpl: fetchMock, notifyError, onUnauthorized }),
    );

    await expect(api.listUsers()).rejects.toBeInstanceOf(AdminApiError);
    expect(getAdminToken()).toBeNull();
    expect(onUnauthorized).toHaveBeenCalledTimes(1);
    expect(notifyError).toHaveBeenCalledTimes(1);
  });

  it('downloads CSV blob for batch export and uploads FormData for QR', async () => {
    setAdminSession('jwt-123', { id: 'adm-1', username: 'root', role: 'super_admin' });
    const fetchMock = vi
      .fn()
      .mockResolvedValueOnce(
        new Response('batch,code\nb1,ABCD-1234', {
          status: 200,
          headers: {
            'Content-Type': 'text/csv',
            'Content-Disposition': 'attachment; filename="cards.csv"',
          },
        }),
      )
      .mockResolvedValueOnce(
        new Response(
          JSON.stringify({
            code: 'OK',
            message: 'success',
            data: { objectKey: 'assets/wechat-groups/sg/qr.png', publicUrl: 'https://oss/qr.png' },
            requestId: 'req_qr',
          }),
          { status: 200, headers: { 'Content-Type': 'application/json' } },
        ),
      );

    const api = createHttpAdminApi(
      new AdminHttpClient({ fetchImpl: fetchMock, notifyError: vi.fn(), onUnauthorized: vi.fn() }),
    );

    const csv = await api.exportRedemptionBatchCsv('bat-001');
    expect(csv.filename).toBe('cards.csv');
    expect(csv.blob.size).toBeGreaterThan(0);

    const file = new File(['png-bytes'], 'qr.png', { type: 'image/png' });
    const qr = await api.uploadSupportGroupQr(file);
    expect(qr.objectKey).toBe('assets/wechat-groups/sg/qr.png');
    const [, uploadInit] = fetchMock.mock.calls[1];
    expect(uploadInit?.body).toBeInstanceOf(FormData);
  });
});

describe('mockAdminStore business invariants', () => {
  it('requires non-empty reason when adjusting user quota and records ledger + audit', async () => {
    await expect(
      mockAdminStore.adjustUserQuota('u-001', { deltaAvailable: 10, reason: '   ' }),
    ).rejects.toThrow('人工调账必须填写原因');

    const beforeUsers = await mockAdminStore.listUsers({ phone: '13800138001' });
    const beforeAvail = beforeUsers.items[0].availableQuota;

    const updated = await mockAdminStore.adjustUserQuota('u-001', {
      deltaAvailable: 15,
      reason: 'VIP 补偿测试',
    });
    expect(updated.availableQuota).toBe(beforeAvail + 15);

    const ledgerRes = await mockAdminStore.listQuotaLedger({ phone: '13800138001' });
    expect(ledgerRes.items[0].changeType).toBe('admin_adjust');
    expect(ledgerRes.items[0].description).toContain('VIP 补偿测试');

    const auditRes = await mockAdminStore.listAuditLogs({ action: 'QUOTA_ADJUST' });
    expect(auditRes.items.length).toBeGreaterThan(0);
  });

  it('validates batch count 1..5000 and masks codes', async () => {
    await expect(
      mockAdminStore.createRedemptionBatch({
        packageId: 'pkg-001',
        batchName: '越界测试',
        channelTag: 'taobao',
        count: 5001,
      }),
    ).rejects.toThrow();

    const codesRes = await mockAdminStore.listRedemptionCodes();
    expect(codesRes.items.length).toBeGreaterThan(0);
    codesRes.items.forEach((item) => {
      expect(item.codeMask).toContain('****');
    });
  });

  it('supports prompt update, reset, and composition preview', async () => {
    const edited = await mockAdminStore.updatePrompt('grounding', '自定义事实规则测试');
    expect(edited.content).toBe('自定义事实规则测试');

    const preview = await mockAdminStore.previewPrompt({
      mode: 'composition',
      key: 'composition',
      sampleTitle: '测试套装',
      sampleMembers: 'A x1, B x2',
    });
    expect(preview.assembledPrompt).toContain('套装成员规则拼装');

    const reset = await mockAdminStore.resetPrompt('grounding');
    expect(reset.content).toBe(reset.defaultContent);
  });
});
