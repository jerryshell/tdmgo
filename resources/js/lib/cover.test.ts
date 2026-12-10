import { describe, expect, it } from 'vitest';

import { coverUrl } from './cover';

const art = 'https://static-cdn.jtvnw.net/ttv-boxart/515025.jpg';

describe('the box art a page asks for', () => {
    it('names the size the caller draws', () => {
        expect(coverUrl(art, 96, 128)).toBe('https://static-cdn.jtvnw.net/ttv-boxart/515025-96x128.jpg');
        expect(coverUrl(art, 70, 96)).toBe('https://static-cdn.jtvnw.net/ttv-boxart/515025-70x96.jpg');
    });

    it('keeps the extension the address carries', () => {
        expect(coverUrl('https://static-cdn.jtvnw.net/ttv-boxart/509663.png', 96, 128)).toBe(
            'https://static-cdn.jtvnw.net/ttv-boxart/509663-96x128.png',
        );
    });

    it('answers an empty address for a game with no art', () => {
        expect(coverUrl('', 96, 128)).toBe('');
        expect(coverUrl('   ', 96, 128)).toBe('');
    });

    it('trims what it was given', () => {
        expect(coverUrl(` ${art} `, 96, 128)).toBe('https://static-cdn.jtvnw.net/ttv-boxart/515025-96x128.jpg');
    });

    it('leaves an address it cannot read as it is, so the art still loads', () => {
        expect(coverUrl('https://static-cdn.jtvnw.net/ttv-boxart/515025', 96, 128)).toBe(
            'https://static-cdn.jtvnw.net/ttv-boxart/515025',
        );
    });
});
