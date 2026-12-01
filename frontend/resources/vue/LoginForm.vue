<template>
	<Section title="Login" subtitle="Sign in to StencilBox with your username and password" :icon="Login03Icon" classes="small">
		<Login
			ref="loginRef"
			:show-default-tabs="false"
			:custom-tabs="[{ id: 'local', label: 'Username & Password' }]"
			loading-message="Signing in…"
			@local-login="onLocalLogin"
		/>
		<div v-if="ssoOptedOut" class="sso-signin">
			<p>You signed out of single sign-on.</p>
			<button type="button" class="neutral" @click="signInWithSSO">Sign in with Single Sign-On</button>
		</div>
	</Section>
</template>

<script setup>
import { ref } from 'vue'
import Login from 'picocrank/vue/components/Login.vue'
import Section from 'picocrank/vue/components/Section.vue'
import { Login03Icon } from '@hugeicons/core-free-icons'
import { clearSSOOptOutCookie, hasSSOOptOut } from '../../scripts/ssoOptOut.js'

const emit = defineEmits(['login-success'])
const loginRef = ref(null)

// After logging out of a proxy JWT session (eg Cloudflare Access) the server sets an opt-out
// cookie so the JWT is ignored; offer a way back to single sign-on.
const ssoOptedOut = ref(hasSSOOptOut(document.cookie))

function signInWithSSO() {
	document.cookie = clearSSOOptOutCookie(window.location.protocol === 'https:')
	// Full reload so the app starts again with the proxy JWT.
	window.location.reload()
}

async function onLocalLogin({ username, password }) {
	try {
		const res = await window.client.loginWithUsernameAndPassword({ username, password })
		if (res.success) {
			loginRef.value?.resetLocalForm()
			emit('login-success')
			return
		}
		loginRef.value?.setLocalLoginError(res.message || 'Login failed')
	} catch (e) {
		console.error('Login failed:', e)
		loginRef.value?.setLocalLoginError('Login failed')
	}
}
</script>

<style scoped>
.sso-signin {
	margin-top: 1.5em;
	padding-top: 1em;
	border-top: 1px solid var(--border-color, #ccc);
	text-align: center;
}
</style>
