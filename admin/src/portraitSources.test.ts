import { afterEach, expect, it, vi } from 'vitest'
import { japanCandidates } from './playerSources'
import { findPortrait } from './portraitSources'

afterEach(() => vi.unstubAllGlobals())

it('resolves verified Japan photos offline, never substituting a different player', async () => {
  const fetch = vi.fn().mockRejectedValue(new Error('offline'))
  vi.stubGlobal('fetch', fetch)
  const names = japanCandidates().map(p => p.name).concat('铃木彩艳','富安健洋','板仓滉','三笘薰','远藤航','久保建英','上田绮世')
  const matched = new Set<string>()
  for (const name of names) {
    const result = await findPortrait(name, '日本')
    if (!result) continue
    expect(result.url).toMatch(/^https:\/\/(upload|thumb)\.wikimedia\.org\/wikipedia\/commons\/(thumb\/)?[a-f0-9]\/[a-f0-9]{2}\/.+\.jpg$/i)
    expect(result.source).toBe('https://commons.wikimedia.org/wiki/File:' + result.url.split('/').pop()?.replace(/^500px-/,''))
    expect(result.author).toMatch(/^[^<>]+$/)
    expect(result.license).toMatch(/^CC/)
    matched.add(result.url)
  }
  expect(matched.size).toBe(25)
  expect(fetch).toHaveBeenCalledTimes(3)
  fetch.mockClear()
  expect(await findPortrait('三笘薰','日本','Kaoru Mitoma','Q44395063')).toMatchObject({author:'Keiteay', license:'CC BY 4.0'})
  expect(await findPortrait('三笘薰','日本','Kaoru Mitoma','Q27067753')).toBeNull()
  expect(await findPortrait('三笘薰','日本','Takefusa Kubo')).toBeNull()
  expect(await findPortrait('Junya Ito','Japan')).toBeNull()
  expect(fetch).not.toHaveBeenCalled()
})

const claim = (id:string) => ({mainsnak:{datavalue:{value:{id}}}})
const person = {
  labels:{mul:{value:'Test Player'}},
  claims:{P31:[claim('Q5')], P106:[claim('Q937857')], P27:[claim('Q17')],
    P18:[{mainsnak:{datavalue:{value:'Test Player.jpg'}}}]},
}
function mockApi(license = 'CC BY-SA 4.0', author = '<a>Test &amp; Co</a>') {
  const fetch = vi.fn(async (url:string) => {
    const params = new URL(url).searchParams
    if (params.get('action') === 'wbsearchentities') return Response.json({search:[{id:'Q123'}]})
    if (params.get('action') === 'wbgetentities') {
      const labels = params.get('languages')?.split('|').includes('mul') ? person.labels : {}
      return Response.json({entities:{Q123:{...person,labels},Q17:{labels:{en:{value:'Japan'}}}}})
    }
    return Response.json({query:{pages:[{title:'File:Test Player.jpg',imageinfo:[{
      url:'https://upload.wikimedia.org/wikipedia/commons/a/ab/Test_Player.jpg?utm_content=original',
      thumburl:'https://thumb.wikimedia.org/wikipedia/commons/thumb/a/ab/Test_Player.jpg/500px-Test_Player.jpg?utm_content=thumbnail',
      extmetadata:{Artist:{value:author},LicenseShortName:{value:license}},
    }]}]}})
  })
  vi.stubGlobal('fetch',fetch)
  return fetch
}

it('checks occupation, country and names, strips author markup and bypasses search with QID', async () => {
  const fetch = mockApi()
  const result = await findPortrait('测试','Japan','Test Player','Q123')
  expect(fetch).toHaveBeenCalledWith(expect.any(String),expect.objectContaining({credentials:'omit',referrerPolicy:'no-referrer'}))
  expect(result).toMatchObject({author:'Test & Co',license:'CC BY-SA 4.0',source:'https://commons.wikimedia.org/wiki/File:Test_Player.jpg'})
  expect(fetch.mock.calls.some(([url]) => url.includes('wbsearchentities'))).toBe(false)
  expect(await findPortrait('Test Player','Japan')).toEqual(result)
  expect(await findPortrait('Another Player','Japan',undefined,'Q123')).toBeNull()
  expect(await findPortrait('Test Player','Brazil',undefined,'Q123')).toBeNull()
  expect(await findPortrait('Test Player','Japan',undefined,'Q123|Q456')).toBeNull()
  fetch.mockResolvedValueOnce(Response.json({entities:{Q123:{...person,claims:{...person.claims,P106:[]}}}}))
  expect(await findPortrait('Test Player','Japan',undefined,'Q123')).toBeNull()
})

it.each(['CC BY-NC 4.0','CC BY-ND 3.0','GFDL','','Unknown'])('rejects unsupported license %s', async license => {
  mockApi(license)
  expect(await findPortrait('Test Player','Japan')).toBeNull()
})

it('rejects missing credits, ambiguous matches and unavailable metadata', async () => {
  const fetch = mockApi('CC BY 4.0','')
  expect(await findPortrait('Test Player','Japan')).toBeNull()
  fetch.mockResolvedValueOnce(Response.json({search:[{id:'Q123'},{id:'Q456'}]}))
    .mockResolvedValueOnce(Response.json({entities:{Q123:person,Q456:person}}))
  expect(await findPortrait('Test Player','Japan')).toBeNull()
  fetch.mockResolvedValueOnce(new Response(null,{status:429}))
  expect(await findPortrait('渡边刚','日本')).toBeNull()
})
