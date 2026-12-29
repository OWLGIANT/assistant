import { chromium } from '@playwright/test';
import fs from 'fs';
import path from 'path';

// 配置
const BASE_URL = process.env.QA_BASE_URL || 'http://43.131.226.176:8000';
const EMAIL = process.env.QA_EMAIL || 'tuzaiziwtx@gmail.com';
const PASSWORD = process.env.QA_PASSWORD || '1325384144@qq';

// 创建输出目录
const OUTPUT_DIR = path.join(process.cwd(), 'qa-output');
const SCREENSHOTS_DIR = path.join(OUTPUT_DIR, 'screenshots');
const DATA_DIR = path.join(OUTPUT_DIR, 'data');

[OUTPUT_DIR, SCREENSHOTS_DIR, DATA_DIR].forEach(dir => {
  if (!fs.existsSync(dir)) {
    fs.mkdirSync(dir, { recursive: true });
  }
});

// 要验收的页面
const PAGES = [
  { name: '登录页', path: '/login', needsAuth: false },
  { name: '首页对话', path: '/', needsAuth: true },
  { name: '长期记忆', path: '/memory', needsAuth: true },
  { name: '知识库', path: '/knowledge', needsAuth: true },
  { name: '追踪', path: '/trace', needsAuth: true },
  { name: '任务', path: '/tasks', needsAuth: true },
  { name: '工具配置', path: '/tools', needsAuth: true },
  { name: '模型配置', path: '/models', needsAuth: true },
  { name: '使用统计', path: '/usage', needsAuth: true },
  { name: '账户', path: '/account', needsAuth: true },
];

async function login(page) {
  console.log('🔐 开始登录...');

  // 访问登录页
  await page.goto(`${BASE_URL}/login`);
  await page.waitForLoadState('networkidle');

  // 截图：登录页初始状态
  await page.screenshot({
    path: path.join(SCREENSHOTS_DIR, '00-login-initial.png'),
    fullPage: true
  });

  // 填写登录表单
  await page.fill('input[type="email"], input[name="email"]', EMAIL);
  await page.fill('input[type="password"], input[name="password"]', PASSWORD);

  // 截图：填写后
  await page.screenshot({
    path: path.join(SCREENSHOTS_DIR, '00-login-filled.png'),
    fullPage: true
  });

  // 点击登录按钮
  await page.click('button[type="submit"], button:has-text("登录")');

  // 等待导航完成
  await page.waitForLoadState('networkidle');
  await page.waitForTimeout(2000);

  // 检查是否登录成功
  const currentUrl = page.url();
  console.log(`✅ 登录完成，当前 URL: ${currentUrl}`);

  // 保存登录态
  const cookies = await page.context().cookies();
  fs.writeFileSync(
    path.join(DATA_DIR, 'auth-cookies.json'),
    JSON.stringify(cookies, null, 2)
  );

  return currentUrl;
}

async function collectPageData(page, pageName, pagePath) {
  console.log(`\n📄 采集页面: ${pageName} (${pagePath})`);

  const url = `${BASE_URL}${pagePath}`;

  try {
    // 访问页面
    await page.goto(url, { timeout: 30000 });
    await page.waitForLoadState('networkidle');
    await page.waitForTimeout(1000);

    const data = {
      name: pageName,
      path: pagePath,
      url: url,
      timestamp: new Date().toISOString(),
      viewport: await page.viewportSize(),
      errors: [],
      warnings: [],
      metrics: {}
    };

    // 1. 截图 - 桌面端
    const screenshotName = `${pageName.replace(/\s+/g, '-')}-desktop`;
    await page.screenshot({
      path: path.join(SCREENSHOTS_DIR, `${screenshotName}.png`),
      fullPage: true
    });
    console.log(`  ✓ 桌面端截图: ${screenshotName}.png`);

    // 2. 截图 - 移动端
    await page.setViewportSize({ width: 375, height: 667 });
    await page.waitForTimeout(500);
    await page.screenshot({
      path: path.join(SCREENSHOTS_DIR, `${screenshotName}-mobile.png`),
      fullPage: true
    });
    console.log(`  ✓ 移动端截图: ${screenshotName}-mobile.png`);

    // 恢复桌面视口
    await page.setViewportSize({ width: 1280, height: 720 });
    await page.waitForTimeout(500);

    // 3. 收集控制台错误和警告
    const consoleMessages = [];
    page.on('console', msg => {
      if (msg.type() === 'error') {
        consoleMessages.push({ type: 'error', text: msg.text() });
      } else if (msg.type() === 'warning') {
        consoleMessages.push({ type: 'warning', text: msg.text() });
      }
    });

    // 4. 检查网络请求
    const failedRequests = [];
    page.on('requestfailed', request => {
      failedRequests.push({
        url: request.url(),
        method: request.method(),
        failure: request.failure()?.errorText
      });
    });

    // 5. 执行页面内的检查脚本
    const pageMetrics = await page.evaluate(() => {
      const results = {
        hasScrollbar: document.documentElement.scrollHeight > window.innerHeight,
        bodyOverflow: window.getComputedStyle(document.body).overflow,
        documentHeight: document.documentElement.scrollHeight,
        viewportHeight: window.innerHeight,
        elements: {
          buttons: document.querySelectorAll('button').length,
          inputs: document.querySelectorAll('input').length,
          links: document.querySelectorAll('a').length,
        },
        // 检查是否有溢出的元素
        overflowElements: []
      };

      // 查找可能溢出的元素
      document.querySelectorAll('*').forEach(el => {
        if (el.scrollWidth > el.clientWidth || el.scrollHeight > el.clientHeight) {
          const rect = el.getBoundingClientRect();
          results.overflowElements.push({
            tag: el.tagName,
            class: el.className,
            scrollWidth: el.scrollWidth,
            clientWidth: el.clientWidth,
            overflow: window.getComputedStyle(el).overflow,
            position: { x: rect.x, y: rect.y, width: rect.width, height: rect.height }
          });
        }
      });

      return results;
    });

    data.metrics = pageMetrics;

    // 6. 检查响应式断点（平板）
    await page.setViewportSize({ width: 768, height: 1024 });
    await page.waitForTimeout(500);
    await page.screenshot({
      path: path.join(SCREENSHOTS_DIR, `${screenshotName}-tablet.png`),
      fullPage: true
    });
    console.log(`  ✓ 平板端截图: ${screenshotName}-tablet.png`);

    // 恢复桌面视口
    await page.setViewportSize({ width: 1280, height: 720 });

    // 7. 保存数据
    data.consoleMessages = consoleMessages;
    data.failedRequests = failedRequests;

    fs.writeFileSync(
      path.join(DATA_DIR, `${screenshotName}.json`),
      JSON.stringify(data, null, 2)
    );

    console.log(`  ✓ 数据已保存: ${screenshotName}.json`);
    console.log(`  ℹ 控制台消息: ${consoleMessages.length} 条`);
    console.log(`  ℹ 失败请求: ${failedRequests.length} 个`);
    console.log(`  ℹ 溢出元素: ${pageMetrics.overflowElements.length} 个`);

    return data;

  } catch (error) {
    console.error(`  ❌ 页面采集失败: ${error.message}`);
    return {
      name: pageName,
      path: pagePath,
      url: url,
      error: error.message,
      timestamp: new Date().toISOString()
    };
  }
}

async function run() {
  console.log('🚀 开始前端 QA 验收');
  console.log(`📍 测试环境: ${BASE_URL}`);
  console.log(`👤 测试账号: ${EMAIL}`);
  console.log(`📁 输出目录: ${OUTPUT_DIR}\n`);

  const browser = await chromium.launch({
    headless: true,
    args: ['--no-sandbox']
  });

  const context = await browser.newContext({
    viewport: { width: 1280, height: 720 },
    userAgent: 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36'
  });

  const page = await context.newPage();

  // 监听控制台
  page.on('console', msg => {
    if (msg.type() === 'error') {
      console.log(`  🔴 Console Error: ${msg.text()}`);
    }
  });

  // 监听请求失败
  page.on('requestfailed', request => {
    console.log(`  🔴 Request Failed: ${request.url()}`);
  });

  const results = {
    startTime: new Date().toISOString(),
    baseUrl: BASE_URL,
    pages: []
  };

  try {
    // 1. 登录
    await login(page);

    // 2. 逐页采集
    for (const pageInfo of PAGES) {
      if (pageInfo.needsAuth === false && pageInfo.path === '/login') {
        // 登录页已经在登录时截图了，跳过
        continue;
      }

      const pageData = await collectPageData(page, pageInfo.name, pageInfo.path);
      results.pages.push(pageData);

      // 避免请求过快
      await page.waitForTimeout(1000);
    }

    results.endTime = new Date().toISOString();
    results.success = true;

  } catch (error) {
    console.error(`\n❌ 执行失败: ${error.message}`);
    results.error = error.message;
    results.success = false;
  } finally {
    await browser.close();
  }

  // 保存总结报告
  fs.writeFileSync(
    path.join(OUTPUT_DIR, 'summary.json'),
    JSON.stringify(results, null, 2)
  );

  console.log(`\n✅ 验收完成！`);
  console.log(`📊 共验收 ${results.pages.length} 个页面`);
  console.log(`📁 输出目录: ${OUTPUT_DIR}`);
  console.log(`\n运行以下命令查看结果:`);
  console.log(`  ls -lh ${SCREENSHOTS_DIR}`);
  console.log(`  cat ${OUTPUT_DIR}/summary.json | jq .`);
}

run().catch(console.error);
