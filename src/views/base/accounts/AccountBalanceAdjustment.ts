import { ref, computed, shallowRef } from 'vue';
import { isAxiosError } from 'axios';

import { useI18n } from '@/locales/helpers.ts';
import { useAccountsStore } from '@/stores/account.ts';
import { useTransactionsStore } from '@/stores/transaction.ts';
import { AccountType } from '@/core/account.ts';
import type { ErrorResponse } from '@/core/api.ts';
import { KnownErrorCode } from '@/consts/api.ts';
import { AMOUNT_FACTOR } from '@/consts/numeral.ts';
import { TRANSACTION_MAX_AMOUNT } from '@/consts/transaction.ts';
import type { Account, AccountBalanceAdjustmentRequest } from '@/models/account.ts';
import { generateRandomUUID } from '@/lib/misc.ts';
import { parseBigDecimal } from '@/lib/numeral.ts';

const minAccountBalance = parseBigDecimal('-9223372036854775808');
const maxAccountBalance = parseBigDecimal('9223372036854775807');

export function useAccountBalanceAdjustment() {
    const { tt, te, getCurrentDecimalSeparator, getCurrentNumeralSystemType, formatAmountToLocalizedNumeralsWithCurrency } = useI18n();
    const accountsStore = useAccountsStore();
    const transactionsStore = useTransactionsStore();
    const account = shallowRef<Account | null>(null);
    const expected = ref('0');
    const amount = ref('');
    const comment = ref('');
    const saving = ref(false);
    const saved = ref(false);
    const error = ref('');
    let lastRequest: AccountBalanceAdjustmentRequest | undefined;

    const actual = computed(() => {
        const digits = getCurrentNumeralSystemType().replaceLocalizedDigitsToWesternArabicDigits(amount.value.trim());
        const normalized = digits.replace(getCurrentDecimalSeparator(), '.');
        if (!/^-?(?:\d{1,17}(?:\.\d{1,2})?|\.\d{1,2})$/.test(normalized)) {
            return null;
        }
        const value = parseBigDecimal(normalized).multiply(AMOUNT_FACTOR);
        return account.value?.isLiability ? value.negate() : value;
    });
    const difference = computed(() => actual.value?.subtract(parseBigDecimal(expected.value)));
    const validation = computed(() => {
        if (!amount.value) {
            return '';
        }
        if (!actual.value || !difference.value) {
            return tt('Amount value is not number');
        }
        if (!actual.value.between(minAccountBalance, maxAccountBalance) || difference.value.abs().greaterThan(TRANSACTION_MAX_AMOUNT)) {
            return tt('Amount value exceeds limitation');
        }
        if (difference.value.isZero()) {
            return tt('The balance already matches');
        }
        return '';
    });
    const canSave = computed(() => !!account.value && available(account.value) && !!actual.value && !validation.value && !saving.value && !saved.value);
    const currentAmount = computed(() => {
        const value = parseBigDecimal(expected.value);
        return formatAmountToLocalizedNumeralsWithCurrency(account.value?.isLiability ? value.negate() : value, account.value?.currency);
    });
    const differenceAmount = computed(() => {
        if (!difference.value) {
            return '';
        }
        const value = account.value?.isLiability ? difference.value.negate() : difference.value;
        const formatted = formatAmountToLocalizedNumeralsWithCurrency(value, account.value?.currency);
        return value.isPositive() ? '+' + formatted : formatted;
    });

    function available(target: Account): boolean {
        return target.type === AccountType.SingleAccount.type && !target.hidden && !accountsStore.allAccountsMap[target.parentId]?.hidden;
    }

    function open(target: Account): void {
        if (saving.value || !available(target)) {
            return;
        }
        account.value = target;
        expected.value = target.balance;
        amount.value = '';
        comment.value = '';
        error.value = '';
        saved.value = false;
        lastRequest = undefined;
    }

    function close(): void {
        if (!saving.value) {
            account.value = null;
        }
    }

    async function submit(): Promise<void> {
        const target = account.value;
        if (!target || !canSave.value || !actual.value) {
            return;
        }
        saving.value = true;
        error.value = '';
        const actualBalance = actual.value.toString();
        if (!lastRequest || lastRequest.expectedBalance !== expected.value || lastRequest.actualBalance !== actualBalance || lastRequest.comment !== comment.value) {
            lastRequest = { id: target.id, expectedBalance: expected.value, actualBalance, comment: comment.value, clientSessionId: generateRandomUUID() };
        }

        try {
            const result = await transactionsStore.adjustAccountBalance(lastRequest);
            expected.value = result.balance;
            saved.value = true;
            await accountsStore.refreshAccountBalances();
        } catch (ex) {
            const response = isAxiosError<ErrorResponse>(ex) ? ex.response?.data : undefined;
            if (response?.errorCode === KnownErrorCode.AccountBalanceChanged) {
                try {
                    await accountsStore.refreshAccountBalances();
                    const refreshed = accountsStore.allAccountsMap[target.id];
                    if (refreshed) {
                        account.value = refreshed;
                        expected.value = refreshed.balance;
                    }
                } catch {
                    error.value = tt('Unable to retrieve account list');
                    return;
                }
            }
            error.value = response?.errorMessage ? te({ error: response }) : tt(saved.value ? 'Unable to retrieve account list' : 'Unable to adjust balance');
        } finally {
            saving.value = false;
        }
    }

    return { account, amount, comment, saving, saved, error, validation, canSave, currentAmount, differenceAmount, available, open, close, submit };
}
