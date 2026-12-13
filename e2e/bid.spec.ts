import AxeBuilder from '@axe-core/playwright'
import { execFileSync } from 'node:child_process'
import { randomUUID } from 'node:crypto'
import { expect, test, type Page } from '@playwright/test'

const access = {
  cedar: process.env.BIDDER_A_CODE ?? '',
  quill: process.env.BIDDER_B_CODE ?? '',
  reviewer: process.env.REVIEWER_CODE ?? '',
}

function sql(query: string) {
  return execFileSync('docker', ['compose', 'exec', '-T', 'db', 'psql', '-X', '-v', 'ON_ERROR_STOP=1',
    '-U', 'bid_admin', '-d', 'bid_room', '-A', '-t', '-c', query], { encoding: 'utf8' })
}

async function login(page: Page, code: string, tender = 'atlas-2026') {
  await page.goto(`/en?tender=${tender}`)
  await page.getByLabel('Access code').fill(code)
  await page.getByRole('button', { name: 'Sign in' }).click()
  await expect(page.getByRole('button', { name: 'Sign out' })).toBeVisible()
}

test('seals terms, denies early review and lets the committee open the original bid after cutoff', async ({ browser, baseURL }) => {
  const tender = 'e2e-' + randomUUID().slice(0, 12)
  const details = 'Private proposal with a hand-finished installation plan.'
  sql(`INSERT INTO tender VALUES ('${tender}', 'Verification tender', 'Doğrulama ihalesi',
       'Temporary electronic submission fixture.', 'Geçici teklif kaydı.', clock_timestamp() + interval '15 minutes')`)
  const bidder = await browser.newPage({ baseURL })
  const other = await browser.newPage({ baseURL })
  const committee = await browser.newPage({ baseURL })
  try {
    await login(bidder, access.cedar, tender)
    const form = bidder.locator('.bid-form')
    const formURL = await form.getAttribute('action')
    const csrf = await form.locator('[name="_token"]').inputValue()
    await bidder.getByLabel('Total price in TRY').fill('38290.50')
    await bidder.getByLabel('Delivery days').fill('23')
    await bidder.getByLabel('Proposal summary').fill(details)
    await bidder.getByRole('button', { name: 'Seal and submit' }).click()
    await expect(bidder.getByRole('heading', { name: 'Submission received' })).toBeVisible()
    await expect(bidder.locator('.receipt code')).toHaveText(/[0-9a-f-]{36}/)
    await expect(bidder.getByText(details, { exact: true })).toHaveCount(0)

    await login(other, access.quill, tender)
    await expect(other.getByRole('heading', { name: 'Submit a sealed proposal' })).toBeVisible()
    await expect(other.locator('.receipt')).toHaveCount(0)
    const otherForm = other.locator('.bid-form')
    const lateURL = await otherForm.getAttribute('action')
    const lateToken = await otherForm.locator('[name="_token"]').inputValue()

    await login(committee, access.reviewer, tender)
    await expect(committee.getByRole('heading', { name: 'Sealed until the deadline' })).toBeVisible()
    const reviewerCSRF = await committee.locator('.current-user [name="_token"]').inputValue()
    const early = await committee.request.post(`/en/tenders/${tender}/review`, { form: { _token: reviewerCSRF } })
    expect(early.ok()).toBe(true)
    expect(await early.text()).toContain('The submission window is still open')
    expect(await early.text()).not.toContain(details)

    sql(`UPDATE tender SET closes_at = clock_timestamp() WHERE id = '${tender}'`)
    const late = await other.request.post(lateURL!, {
      form: { _token: lateToken, amount: '115.00', lead_days: '12', summary: 'This offer arrives after closing.' },
    })
    expect(await late.text()).toContain('The deadline has passed')
    await committee.reload()
    await committee.getByRole('button', { name: 'Open sealed bids' }).click()
    await expect(committee.getByText(details, { exact: true })).toBeVisible()
    await expect(committee.locator('.proposals')).toContainText('38,290.50 TRY')
    await expect(committee.locator('.proposals li')).toHaveCount(1)

    const repeat = await bidder.request.post(formURL!, { form: { _token: csrf, amount: '38290.50', lead_days: '23', summary: details } })
    expect(await repeat.text()).toContain('Your sealed proposal was recorded')
    expect(sql(`SELECT count(*) FROM sealed_bid WHERE tender_id = '${tender}'`).trim()).toBe('1')
    expect(sql(`SELECT string_agg(action, ',' ORDER BY id) FROM audit_event WHERE tender_id = '${tender}'`).trim())
      .toBe('bid_received,review_opened')
  } finally {
    await Promise.all([bidder.close(), other.close(), committee.close()])
    sql(`DELETE FROM audit_event WHERE tender_id = '${tender}'; DELETE FROM sealed_bid WHERE tender_id = '${tender}'; DELETE FROM tender WHERE id = '${tender}';`)
  }
})

test('rejects role bypass and unsigned form submissions', async ({ page }) => {
  await login(page, access.cedar)
  const review = await page.request.post('/en/tenders/print-2026/review', {
    form: { _token: await page.locator('.current-user [name="_token"]').inputValue() },
  })
  expect(review.status()).toBe(403)
  const csrf = await page.request.post('/en/tenders/atlas-2026/bid', { form: { amount: '9000' } })
  expect([403, 419]).toContain(csrf.status())
})

test('renders the Turkish mobile tender workspace and passes the accessibility scan', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await page.goto('/')
  await page.getByRole('link', { name: 'Türkçe' }).click()
  await expect(page.locator('html')).toHaveAttribute('lang', 'tr')
  await expect(page.getByRole('heading', { name: 'Kapalı teklif masası' })).toBeVisible()
  await expect(page.getByText('Son teslim tarihi')).toBeVisible()
  await page.getByRole('link', { name: /Baskı hizmetleri/ }).focus()
  await page.keyboard.press('Enter')
  await expect(page.getByRole('heading', { name: 'Baskı hizmetleri çerçeve alımı' })).toBeVisible()
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(390)
  const scan = await new AxeBuilder({ page }).withTags(['wcag2a', 'wcag2aa', 'wcag21aa']).analyze()
  expect(scan.violations).toEqual([])
})
