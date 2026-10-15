package signing

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/asn1"
	"hash/crc32"
	"math/big"
	"testing"

	"cloud.google.com/go/kms/apiv1/kmspb"
	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/kms"
	"github.com/aws/aws-sdk-go-v2/service/kms/types"
	"github.com/golang-jwt/jwt/v5"
	"github.com/googleapis/gax-go/v2"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

type awsMock struct {
	metadata *kms.GetPublicKeyOutput
	sign     func(*kms.SignInput) (*kms.SignOutput, error)
}

func (m *awsMock) GetPublicKey(context.Context, *kms.GetPublicKeyInput, ...func(*kms.Options)) (*kms.GetPublicKeyOutput, error) {
	return m.metadata, nil
}
func (m *awsMock) Sign(_ context.Context, r *kms.SignInput, _ ...func(*kms.Options)) (*kms.SignOutput, error) {
	return m.sign(r)
}

type gcpMock struct {
	metadata *kmspb.PublicKey
	sign     func(*kmspb.AsymmetricSignRequest) (*kmspb.AsymmetricSignResponse, error)
}

func (m *gcpMock) GetPublicKey(context.Context, *kmspb.GetPublicKeyRequest, ...gax.CallOption) (*kmspb.PublicKey, error) {
	return m.metadata, nil
}
func (m *gcpMock) AsymmetricSign(_ context.Context, r *kmspb.AsymmetricSignRequest, _ ...gax.CallOption) (*kmspb.AsymmetricSignResponse, error) {
	return m.sign(r)
}

func (m *gcpMock) Close() error { return nil }

func TestAWSRoundTrip(t *testing.T) {
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	for name, spec := range SupportedAwsAlgorithms {
		t.Run(name, func(t *testing.T) {
			var private crypto.Signer = rsaKey
			keySpec := types.KeySpecRsa2048
			hash := crypto.SHA256
			switch name {
			case "RS384", "PS384", "ES384":
				hash = crypto.SHA384
			case "RS512", "PS512", "ES512":
				hash = crypto.SHA512
			}
			switch name {
			case "ES256", "ES384", "ES512":
				curve := elliptic.P256()
				keySpec = types.KeySpecEccNistP256
				if name == "ES384" {
					curve = elliptic.P384()
					keySpec = types.KeySpecEccNistP384
				}
				if name == "ES512" {
					curve = elliptic.P521()
					keySpec = types.KeySpecEccNistP521
				}
				k, e := ecdsa.GenerateKey(curve, rand.Reader)
				if e != nil {
					t.Fatal(e)
				}
				private = k
			case "EdDSA", "Ed25519":
				_, k, e := ed25519.GenerateKey(rand.Reader)
				if e != nil {
					t.Fatal(e)
				}
				private = k
				keySpec = types.KeySpecEccNistEdwards25519
			}
			m := &awsMock{metadata: &kms.GetPublicKeyOutput{KeyId: aws.String("concrete-arn"), PublicKey: []byte{1}, KeyUsage: types.KeyUsageTypeSignVerify, KeySpec: keySpec, SigningAlgorithms: []types.SigningAlgorithmSpec{spec.KmsSpec}}}
			input := []byte("header.payload")
			m.sign = func(r *kms.SignInput) (*kms.SignOutput, error) {
				if aws.ToString(r.KeyId) != "concrete-arn" {
					t.Fatal("alias was not pinned")
				}
				var opts crypto.SignerOpts = hash
				if name == "EdDSA" || name == "Ed25519" {
					if r.MessageType != types.MessageTypeRaw || string(r.Message) != string(input) || r.SigningAlgorithm != types.SigningAlgorithmSpecEd25519Sha512 {
						t.Fatal("incorrect Ed25519 request")
					}
					opts = crypto.Hash(0)
				} else {
					h := hash.New()
					h.Write(input)
					if r.MessageType != types.MessageTypeDigest || string(r.Message) != string(h.Sum(nil)) {
						t.Fatal("incorrect digest")
					}
					if name == "PS256" || name == "PS384" || name == "PS512" {
						opts = &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: hash}
					}
				}
				sig, e := private.Sign(rand.Reader, r.Message, opts)
				return &kms.SignOutput{Signature: sig}, e
			}
			p, e := NewAWSProvider(m)
			if e != nil {
				t.Fatal(e)
			}
			k, e := p.ResolveSigner(context.Background(), ResolveParams{KID: "jwt-id", ProviderKeyRef: "alias/test", Algorithm: name})
			if e != nil {
				t.Fatal(e)
			}
			if k.KID != "jwt-id" {
				t.Fatal("lost JWT kid")
			}
			sig, e := k.Signer.Sign(context.Background(), input)
			if e != nil {
				t.Fatal(e)
			}
			methodName := name
			if name == "Ed25519" {
				methodName = "EdDSA"
			}
			if e = jwt.GetSigningMethod(methodName).Verify(string(input), sig, private.Public()); e != nil {
				t.Fatal(e)
			}
		})
	}
}

func TestAWSRejectsIncompatibleMetadata(t *testing.T) {
	for _, spec := range []types.KeySpec{types.KeySpecRsa2048, types.KeySpecEccSecgP256k1} {
		m := &awsMock{metadata: &kms.GetPublicKeyOutput{KeyId: aws.String("arn"), PublicKey: []byte{1}, KeyUsage: types.KeyUsageTypeSignVerify, KeySpec: spec, SigningAlgorithms: []types.SigningAlgorithmSpec{types.SigningAlgorithmSpecEcdsaSha256}}}
		p, _ := NewAWSProvider(m)
		if _, e := p.ResolveSigner(context.Background(), ResolveParams{KID: "kid", ProviderKeyRef: "arn", Algorithm: "ES256"}); e == nil {
			t.Fatal("accepted wrong curve/family")
		}
	}
	m := &awsMock{metadata: &kms.GetPublicKeyOutput{KeyId: aws.String("arn"), PublicKey: []byte{1}, KeyUsage: types.KeyUsageTypeSignVerify, KeySpec: types.KeySpecRsa2048}}
	p, _ := NewAWSProvider(m)
	if _, e := p.ResolveSigner(context.Background(), ResolveParams{KID: "kid", ProviderKeyRef: "arn", Algorithm: "RS256"}); e == nil {
		t.Fatal("accepted unavailable algorithm")
	}
}

func TestGCPRoundTripAndIntegrity(t *testing.T) {
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"RS256", "PS256", "ES256", "ES384", "EdDSA"} {
		t.Run(name, func(t *testing.T) {
			var private crypto.Signer = rsaKey
			actual := kmspb.CryptoKeyVersion_RSA_SIGN_PKCS1_2048_SHA256
			switch name {
			case "PS256":
				actual = kmspb.CryptoKeyVersion_RSA_SIGN_PSS_2048_SHA256
			case "ES256", "ES384":
				curve := elliptic.P256()
				actual = kmspb.CryptoKeyVersion_EC_SIGN_P256_SHA256
				if name == "ES384" {
					curve = elliptic.P384()
					actual = kmspb.CryptoKeyVersion_EC_SIGN_P384_SHA384
				}
				k, e := ecdsa.GenerateKey(curve, rand.Reader)
				if e != nil {
					t.Fatal(e)
				}
				private = k
			case "EdDSA":
				actual = kmspb.CryptoKeyVersion_EC_SIGN_ED25519
				_, k, e := ed25519.GenerateKey(rand.Reader)
				if e != nil {
					t.Fatal(e)
				}
				private = k
			}
			m := &gcpMock{metadata: &kmspb.PublicKey{Name: "version/3", Pem: "public-key", Algorithm: actual}}
			corrupt := ""
			m.sign = func(r *kmspb.AsymmetricSignRequest) (*kmspb.AsymmetricSignResponse, error) {
				message := r.Data
				var opts crypto.SignerOpts = crypto.Hash(0)
				checksum := r.DataCrc32C
				if r.Digest != nil {
					message = r.Digest.GetSha256()
					opts = crypto.SHA256
					if name == "ES384" {
						message = r.Digest.GetSha384()
						opts = crypto.SHA384
					}
					checksum = r.DigestCrc32C
				}
				if checksum == nil || checksum.Value != int64(crc32.Checksum(message, crc32cTable)) {
					t.Fatal("missing/incorrect request checksum")
				}
				if name == "PS256" {
					opts = &rsa.PSSOptions{SaltLength: rsa.PSSSaltLengthEqualsHash, Hash: crypto.SHA256}
				}
				sig, e := private.Sign(rand.Reader, message, opts)
				if e != nil {
					return nil, e
				}
				res := &kmspb.AsymmetricSignResponse{Name: r.Name, Signature: sig, VerifiedDigestCrc32C: true, VerifiedDataCrc32C: true, SignatureCrc32C: wrapperspb.Int64(int64(crc32.Checksum(sig, crc32cTable)))}
				switch corrupt {
				case "name":
					res.Name = "other"
				case "input":
					res.VerifiedDataCrc32C = false
					res.VerifiedDigestCrc32C = false
				case "signature":
					res.SignatureCrc32C.Value++
				case "missing":
					res.SignatureCrc32C = nil
				}
				return res, nil
			}
			p, _ := NewGCPProvider(m)
			k, e := p.ResolveSigner(context.Background(), ResolveParams{KID: "jwt-id", ProviderKeyRef: "version/3", Algorithm: name})
			if e != nil {
				t.Fatal(e)
			}
			if k.KID != "jwt-id" {
				t.Fatal("lost JWT kid")
			}
			sig, e := k.Signer.Sign(context.Background(), []byte("header.payload"))
			if e != nil {
				t.Fatal(e)
			}
			if e = jwt.GetSigningMethod(name).Verify("header.payload", sig, private.Public()); e != nil {
				t.Fatal(e)
			}
			for _, failure := range []string{"name", "input", "signature", "missing"} {
				corrupt = failure
				if _, e = k.Signer.Sign(context.Background(), []byte("header.payload")); e == nil {
					t.Fatalf("accepted corrupt %s", failure)
				}
			}
		})
	}
}

func TestGCPAlgorithmCompatibility(t *testing.T) {
	for _, actual := range []kmspb.CryptoKeyVersion_CryptoKeyVersionAlgorithm{
		kmspb.CryptoKeyVersion_RSA_SIGN_PKCS1_2048_SHA256,
		kmspb.CryptoKeyVersion_RSA_SIGN_PKCS1_3072_SHA256,
		kmspb.CryptoKeyVersion_RSA_SIGN_PKCS1_4096_SHA256,
		kmspb.CryptoKeyVersion_RSA_SIGN_PSS_2048_SHA256,
	} {
		m := &gcpMock{metadata: &kmspb.PublicKey{Name: "version", Pem: "key", Algorithm: actual}}
		p, _ := NewGCPProvider(m)
		_, e := p.ResolveSigner(context.Background(), ResolveParams{KID: "kid", ProviderKeyRef: "version", Algorithm: "RS256"})
		wantError := actual == kmspb.CryptoKeyVersion_RSA_SIGN_PSS_2048_SHA256
		if (e != nil) != wantError {
			t.Fatalf("%s: %v", actual, e)
		}
	}
}

func TestConvertECDSARejectsMalformed(t *testing.T) {
	for _, pair := range []ecdsaSignature{{big.NewInt(-1), big.NewInt(1)}, {big.NewInt(0), big.NewInt(1)}, {new(big.Int).Lsh(big.NewInt(1), 256), big.NewInt(1)}} {
		der, e := asn1.Marshal(pair)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = convertEcdsa(der, 32); e == nil {
			t.Fatal("accepted invalid component")
		}
	}
	der, _ := asn1.Marshal(ecdsaSignature{big.NewInt(1), big.NewInt(1)})
	if _, e := convertEcdsa(append(der, 0), 32); e == nil {
		t.Fatal("accepted trailing data")
	}
}
