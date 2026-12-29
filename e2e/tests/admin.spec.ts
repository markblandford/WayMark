import { test, expect } from '@playwright/test';

// The dev build signs every request in as dev@localhost, an admin.
test('admin adds a user', async ({ page }) => {
  const email = `friend-${Date.now()}@example.com`;

  await page.goto('/admin/users');
  await page.getByLabel('Email').fill(email);
  await page.getByRole('button', { name: 'Add user' }).click();

  await expect(page.getByRole('status')).toContainText(`Added ${email}`);
  await expect(page.getByRole('status')).toContainText('Cloudflare Access policy');
  const row = page.getByRole('row', { name: email });
  await expect(row).toContainText('no');
  await expect(row).toContainText('enabled');
});
