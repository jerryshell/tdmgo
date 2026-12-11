// Box art from Twitch's CDN.
//
// The address the snapshot carries has no size on it: `removeDimensions` in
// `miner/inventory.go` takes the `-285x380` off the URL Twitch answers with,
// because one piece of art serves a card, a row and a phone. The same address
// with no size answers the 600x800 original, which measured 572 KB for one
// cover, so a page asks for the pixels it draws instead: 96x128 for the same
// art measured 4.7 KB.

/** The directory whose art Twitch answers at any pixel size. A reward's own
 *  image is served beside it from a directory that does not resize: a size on
 *  that address answers 404, so it keeps the address it came with. */
const resizableArt = '/ttv-boxart/';

/** coverUrl names one box art at a pixel size, and an empty address stays
 *  empty so a caller draws its own placeholder instead of a broken image.
 *
 *  Twitch's box art is a plain path with an image extension and no query
 *  string. An address that does not end that way is returned as it is: the
 *  original still loads, and guessing at a suffix would only break it. */
export function coverUrl(baseUrl: string, width: number, height: number): string {
    const base = baseUrl.trim();

    if (base === '' || !base.includes(resizableArt)) {
        return base;
    }

    return base.replace(/\.([a-z0-9]+)$/i, `-${width}x${height}.$1`);
}
