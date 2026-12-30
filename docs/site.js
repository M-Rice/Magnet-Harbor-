'use strict';

const movie = document.querySelector('video');
const watch = document.querySelector('#watch');
const notice = document.querySelector('#notice');
const switches = [...document.querySelectorAll('.switcher')];

/** Keep toggles, visible content, and the current recording in sync. */
function choose(button) {
  const controls = button.parentElement.querySelectorAll('button');
  for (const control of controls) {
    const target = document.getElementById(control.getAttribute('aria-controls'));
    target.hidden = control !== button;
    control.setAttribute('aria-pressed', String(!target.hidden));
    if (target.hidden && target.contains(movie)) movie.pause();
  }
}

for (const group of switches) {
  choose(group.querySelector('[aria-pressed="true"]'));
  for (const button of group.querySelectorAll('button')) {
    button.addEventListener('click', () => choose(button));
  }
}

watch.addEventListener('click', async () => {
  choose(document.querySelector('[aria-controls="movie"]'));
  document.querySelector('#demo').scrollIntoView();
  movie.focus({ preventScroll: true });
  try {
    await movie.play();
  } catch (error) {
    if (error.name !== 'AbortError') showMovieHelp();
  }
});

/** Leave the animated alternative and description available on codec failure. */
function showMovieHelp() {
  const fallback = document.querySelector('#description a');
  fallback.textContent = '如果录像无法播放，请查看演示动图';
  if (!movie.closest('figure').hidden) fallback.focus({ preventScroll: true });
}

movie.addEventListener('error', showMovieHelp);

/** Copy exactly the displayed snippet or select it for manual copying. */
async function copySnippet(button) {
  const code = button.closest('.terminal').querySelector('code');
  const label = button.querySelector('span');
  const original = label.textContent;
  button.disabled = true;
  try {
    await navigator.clipboard.writeText(code.textContent);
    label.textContent = '已复制';
    notice.textContent = '命令已复制到剪贴板';
  } catch {
    const range = document.createRange();
    range.selectNodeContents(code);
    const selection = window.getSelection();
    selection.removeAllRanges();
    selection.addRange(range);
    label.textContent = '请手动复制';
    notice.textContent = '剪贴板不可用，已选中命令，请手动复制。';
  } finally {
    setTimeout(() => {
      label.textContent = original;
      button.disabled = false;
      notice.textContent = '';
    }, 2500);
  }
}

for (const button of document.querySelectorAll('.copy')) {
  button.addEventListener('click', () => copySnippet(button));
}
