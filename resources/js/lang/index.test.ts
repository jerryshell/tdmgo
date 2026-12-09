import { describe, expect, it } from 'vitest';

import { en, translate, zhCN } from './index';

describe('translate', () => {
    it('reads the chosen language', () => {
        expect(translate('zh-CN', 'nav.dashboard')).toBe('仪表盘');
        expect(translate('en', 'nav.dashboard')).toBe('Dashboard');
    });

    it('falls back to English for a language it does not know', () => {
        expect(translate('klingon', 'nav.dashboard')).toBe('Dashboard');
    });

    it('fills the placeholders a message names', () => {
        expect(translate('en', 'dashboard.viewers', { count: 1283 })).toBe('1283 viewers');
        expect(translate('zh-CN', 'dashboard.viewers', { count: 1283 })).toBe('1283 名观众');
    });

    it('leaves a placeholder alone when the value is missing', () => {
        expect(translate('en', 'dashboard.viewers')).toBe('{count} viewers');
    });

    it('keeps a message without placeholders as written', () => {
        expect(translate('en', 'common.saved')).toBe(en['common.saved']);
        expect(translate('zh-CN', 'common.saved')).toBe(zhCN['common.saved']);
    });
});
