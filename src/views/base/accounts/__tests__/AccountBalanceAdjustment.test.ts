import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { BigDecimal } from '@/core/numeral.ts';
import { AccountCategory } from '@/core/account.ts';
import { Account } from '@/models/account.ts';
import type { AccountBalanceAdjustmentRequest, AccountBalanceAdjustmentResponse } from '@/models/account.ts';
import { useAccountBalanceAdjustment } from '../AccountBalanceAdjustment.ts';

const stores = vi.hoisted(() => ({
    allAccountsMap: {} as Record<string, Account>,
    refreshAccountBalances: vi.fn<() => Promise<void>>(),
    adjustAccountBalance: vi.fn<(request: AccountBalanceAdjustmentRequest) => Promise<AccountBalanceAdjustmentResponse>>()
}));
vi.mock('@/stores/account.ts', () => ({ useAccountsStore: () => stores }));
vi.mock('@/stores/transaction.ts', () => ({ useTransactionsStore: () => stores }));
vi.mock('@/lib/misc.ts', () => ({ generateRandomUUID: () => crypto.randomUUID() }));
vi.mock('@/locales/helpers.ts', () => ({
    useI18n: () => ({
        tt: (key: string) => key,
        te: (response: { error: { errorMessage: string } }) => response.error.errorMessage,
        getCurrentDecimalSeparator: () => '.',
        getCurrentNumeralSystemType: () => ({ replaceLocalizedDigitsToWesternArabicDigits: (text: string) => text }),
        formatAmountToLocalizedNumeralsWithCurrency: (amount: BigDecimal) => amount.toString()
    })
}));

function fixture(balance: string, category = AccountCategory.Cash): Account {
    const account = Account.of({
        id: '1', parentId: '0', name: 'Test', category: category.type, type: 1, currency: 'CNY',
        balance, icon: '1', iconType: 1, color: '', comment: '', hidden: false, displayOrder: 0
    });
    stores.allAccountsMap[account.id] = account;
    return account;
}

describe('account balance adjustment', () => {
    beforeEach(() => { stores.allAccountsMap = {}; });

    it('previews debt as an amount owed and posts signed cents only once', async () => {
        const form = useAccountBalanceAdjustment();
        form.open(fixture('-1200', AccountCategory.CreditCard));
        expect(form.currentAmount.value).toBe('1200');
        expect(form.canSave.value).toBe(false);
        form.amount.value = '12.00';
        expect(form.canSave.value).toBe(false);
        form.amount.value = '0.00';
        expect(form.differenceAmount.value).toBe('-1200');
        stores.adjustAccountBalance.mockResolvedValue({ balance: '0', transactionId: '2' });
        await Promise.all([form.submit(), form.submit()]);
        expect(stores.adjustAccountBalance).toHaveBeenCalledTimes(1);
        expect(stores.adjustAccountBalance.mock.calls[0]?.[0]).toMatchObject({ actualBalance: '0', expectedBalance: '-1200' });
        expect(form.saved.value).toBe(true);
    });

    it('requires a second confirmation after refreshing a stale balance', async () => {
        const form = useAccountBalanceAdjustment();
        form.open(fixture('320'));
        form.amount.value = '5.00';
        stores.adjustAccountBalance.mockRejectedValueOnce({
            isAxiosError: true, response: { data: { errorCode: 204030, errorMessage: 'account balance has changed' } }
        });
        stores.refreshAccountBalances.mockImplementationOnce(async () => { fixture('400'); });
        await form.submit();
        expect(form.differenceAmount.value).toBe('+100');
        expect(form.error.value).toBe('account balance has changed');
        expect(stores.adjustAccountBalance).toHaveBeenCalledTimes(1);
        stores.adjustAccountBalance.mockResolvedValue({ balance: '500', transactionId: '3' });
        await form.submit();
        expect(stores.adjustAccountBalance.mock.calls[1]?.[0]).toMatchObject({ expectedBalance: '400', actualBalance: '500' });
    });

    it('keeps large balances exact and reuses the confirmation on a network retry', async () => {
        const account = fixture('9007199254740993');
        expect(account.numericBalance).toBe(0);
        const form = useAccountBalanceAdjustment();
        form.open(account);
        form.amount.value = '90071992547409.94';
        expect(form.differenceAmount.value).toBe('+1');
        stores.adjustAccountBalance.mockRejectedValueOnce(new Error('offline'));
        await form.submit();
        stores.adjustAccountBalance.mockResolvedValue({ balance: '9007199254740994', transactionId: '3' });
        await form.submit();
        const [first, retry] = stores.adjustAccountBalance.mock.calls;
        expect(first?.[0]).toEqual(retry?.[0]);
        expect(first?.[0]).toMatchObject({ actualBalance: '9007199254740994', expectedBalance: '9007199254740993' });
    });
});
