package stores

import (
	"testing"

	"github.com/getsops/sops/v3"
	"github.com/stretchr/testify/assert"
)

func TestTokenizeFlat(t *testing.T) {
	input := "bar"
	expected := []token{mapToken{"bar"}}
	tokenized, err := tokenize(input)
	assert.NoError(t, err)
	assert.Equal(t, expected, tokenized)
}

func TestTokenizeMap(t *testing.T) {
	input := "bar" + mapSeparator + "foo"
	expected := []token{mapToken{"bar"}, mapToken{"foo"}}
	tokenized, err := tokenize(input)
	assert.NoError(t, err)
	assert.Equal(t, expected, tokenized)
}

func TestTokenizeList(t *testing.T) {
	input := "bar" + listSeparator + "10"
	expected := []token{mapToken{"bar"}, listToken{10}}
	tokenized, err := tokenize(input)
	assert.NoError(t, err)
	assert.Equal(t, expected, tokenized)
}

func TestTokenizeNested(t *testing.T) {
	input := "bar" + listSeparator + "10" + mapSeparator + "baz"
	expected := []token{mapToken{"bar"}, listToken{10}, mapToken{"baz"}}
	tokenized, err := tokenize(input)
	assert.NoError(t, err)
	assert.Equal(t, expected, tokenized)
}

func TestUnflattenTreeBranch(t *testing.T) {
	var (
		input = sops.TreeBranch{
			sops.TreeItem{
				Key:   "key1__list_0",
				Value: "foo",
			},
			sops.TreeItem{
				Key:   "key2__list_0",
				Value: "foo",
			},
			sops.TreeItem{
				Key:   "key2__list_1__map_foo",
				Value: "bar",
			},
			sops.TreeItem{
				Key:   "key2__list_1__map_baz",
				Value: "bam",
			},
			sops.TreeItem{
				Key:   "key3__map_foo",
				Value: "bar",
			},
			sops.TreeItem{
				Key:   "key3__map_baz",
				Value: "bam",
			},
			sops.TreeItem{
				Key:   "key4__map_foo",
				Value: "bar",
			},
			sops.TreeItem{
				Key:   "key4__map_baz",
				Value: "bam",
			},
		}
		expectedOutput = sops.TreeBranch{
			sops.TreeItem{
				Key: "key1",
				Value: []interface{}{
					"foo",
				},
			},
			sops.TreeItem{
				Key: "key2",
				Value: []interface{}{
					"foo",
					sops.TreeBranch{
						sops.TreeItem{
							Key:   "baz",
							Value: "bam",
						},
						sops.TreeItem{
							Key:   "foo",
							Value: "bar",
						},
					},
				},
			},
			sops.TreeItem{
				Key: "key3",
				Value: sops.TreeBranch{
					sops.TreeItem{
						Key:   "baz",
						Value: "bam",
					},
					sops.TreeItem{
						Key:   "foo",
						Value: "bar",
					},
				},
			},
			sops.TreeItem{
				Key: "key4",
				Value: sops.TreeBranch{
					sops.TreeItem{
						Key:   "baz",
						Value: "bam",
					},
					sops.TreeItem{
						Key:   "foo",
						Value: "bar",
					},
				},
			},
		}

		inputDupe = sops.TreeBranch{
			sops.TreeItem{
				Key:   "key1__list_0",
				Value: "foo",
			},
			sops.TreeItem{
				Key:   "key1__list_0",
				Value: "bar",
			},
		}

		inputSkip1 = sops.TreeBranch{
			sops.TreeItem{
				Key:   "key1__list_0",
				Value: "foo",
			},
			sops.TreeItem{
				Key:   "key1__list_999999999999",
				Value: "bar",
			},
		}

		inputSkip2 = sops.TreeBranch{
			sops.TreeItem{
				Key:   "key1__list_1",
				Value: "foo",
			},
		}

		inputCollision1 = sops.TreeBranch{
			sops.TreeItem{
				Key:   "key1__list_0",
				Value: "foo",
			},
			sops.TreeItem{
				Key:   "key1__map_foo",
				Value: "bar",
			},
		}

		inputCollision2 = sops.TreeBranch{
			sops.TreeItem{
				Key:   "key1",
				Value: "foo",
			},
			sops.TreeItem{
				Key:   "key1__list_0",
				Value: "bar",
			},
		}

		inputNested6 = sops.TreeBranch{
			sops.TreeItem{
				Key:   "key_groups__list_0__map_kms__list_0__map_context__map_foobar",
				Value: "bazbam",
			},
		}
		expectedOutputNested6 = sops.TreeBranch{
			sops.TreeItem{
				Key: "key_groups",
				Value: []interface{}{
					sops.TreeBranch{
						sops.TreeItem{
							Key: "kms",
							Value: []interface{}{
								sops.TreeBranch{
									sops.TreeItem{
										Key: "context",
										Value: sops.TreeBranch{
											sops.TreeItem{
												Key:   "foobar",
												Value: "bazbam",
											},
										},
									},
								},
							},
						},
					},
				},
			},
		}

		inputNested8 = sops.TreeBranch{
			sops.TreeItem{
				Key:   "key_groups__list_0__map_kms__list_0__map_context__map_foobar__list_0__map_final",
				Value: "bazbam",
			},
		}
		expectedOutputNested8 = sops.TreeBranch{
			sops.TreeItem{
				Key: "key_groups",
				Value: []interface{}{
					sops.TreeBranch{
						sops.TreeItem{
							Key: "kms",
							Value: []interface{}{
								sops.TreeBranch{
									sops.TreeItem{
										Key: "context",
										Value: sops.TreeBranch{
											sops.TreeItem{
												Key: "foobar",
												Value: []interface{}{
													sops.TreeBranch{
														sops.TreeItem{
															Key:   "final",
															Value: "bazbam",
														},
													},
												},
											},
										},
									},
								},
							},
						},
					},
				},
			},
		}

		inputNested9 = sops.TreeBranch{
			sops.TreeItem{
				Key:   "key_groups__list_0__map_kms__list_0__map_context__map_foobar__list_0__map_final__map_one_more",
				Value: "bazbam",
			},
		}
	)

	output, err := unflattenTreeBranch(input)
	assert.Nil(t, err)
	assert.Equal(t, output, expectedOutput)

	output, err = unflattenTreeBranch(inputDupe)
	assert.NotNil(t, err)
	assert.Equal(t, "Error while unflattening \"key1__list_0\": Duplicate value", err.Error())
	assert.Nil(t, output)

	output, err = unflattenTreeBranch(inputSkip1)
	assert.NotNil(t, err)
	assert.Equal(t, "Error while unflattening: Incomplete list", err.Error())
	assert.Nil(t, output)

	output, err = unflattenTreeBranch(inputSkip2)
	assert.NotNil(t, err)
	assert.Equal(t, "Error while unflattening: Incomplete list", err.Error())
	assert.Nil(t, output)

	output, err = unflattenTreeBranch(inputCollision1)
	assert.NotNil(t, err)
	assert.Equal(t, "Error while unflattening: Type mismatch", err.Error())
	assert.Nil(t, output)

	output, err = unflattenTreeBranch(inputCollision2)
	assert.NotNil(t, err)
	assert.Equal(t, "Error while unflattening: Type mismatch", err.Error())
	assert.Nil(t, output)

	output, err = unflattenTreeBranch(sops.TreeBranch{})
	assert.Nil(t, err)
	assert.Equal(t, sops.TreeBranch{}, output)

	output, err = unflattenTreeBranch(inputNested6)
	assert.Nil(t, err)
	assert.Equal(t, expectedOutputNested6, output)

	output, err = unflattenTreeBranch(inputNested8)
	assert.Nil(t, err)
	assert.Equal(t, expectedOutputNested8, output)

	output, err = unflattenTreeBranch(inputNested9)
	assert.NotNil(t, err)
	assert.Equal(
		t,
		"Error while unflattening \"key_groups__list_0__map_kms__list_0__map_context__map_foobar__list_0__map_final__map_one_more\": too deeply nested structure",
		err.Error(),
	)
	assert.Nil(t, output)
}

func TestFlattenTreeBranch(t *testing.T) {
	var (
		input = sops.TreeBranch{
			sops.TreeItem{
				Key: "key1",
				Value: []interface{}{
					"foo",
				},
			},
			sops.TreeItem{
				Key: "key2",
				Value: []interface{}{
					"foo",
					sops.TreeBranch{
						sops.TreeItem{
							Key:   "foo",
							Value: "bar",
						},
						sops.TreeItem{
							Key:   "baz",
							Value: "bam",
						},
					},
				},
			},
			sops.TreeItem{
				Key: "key3",
				Value: sops.TreeBranch{
					sops.TreeItem{
						Key:   "foo",
						Value: "bar",
					},
					sops.TreeItem{
						Key:   "baz",
						Value: "bam",
					},
				},
			},
			sops.TreeItem{
				Key: "key4",
				Value: sops.TreeBranch{
					sops.TreeItem{
						Key:   "foo",
						Value: "bar",
					},
					sops.TreeItem{
						Key:   "baz",
						Value: "bam",
					},
				},
			},
		}
		expectedOutput = sops.TreeBranch{
			sops.TreeItem{
				Key:   "prefixkey1__list_0",
				Value: "foo",
			},
			sops.TreeItem{
				Key:   "prefixkey2__list_0",
				Value: "foo",
			},
			sops.TreeItem{
				Key:   "prefixkey2__list_1__map_foo",
				Value: "bar",
			},
			sops.TreeItem{
				Key:   "prefixkey2__list_1__map_baz",
				Value: "bam",
			},
			sops.TreeItem{
				Key:   "prefixkey3__map_foo",
				Value: "bar",
			},
			sops.TreeItem{
				Key:   "prefixkey3__map_baz",
				Value: "bam",
			},
			sops.TreeItem{
				Key:   "prefixkey4__map_foo",
				Value: "bar",
			},
			sops.TreeItem{
				Key:   "prefixkey4__map_baz",
				Value: "bam",
			},
		}

		inputDupe = sops.TreeBranch{
			sops.TreeItem{
				Key:   "key1",
				Value: "foo",
			},
			sops.TreeItem{
				Key:   "key1",
				Value: "bar",
			},
		}
	)

	output, err := flattenTreeBranch(input, "prefix")
	assert.Nil(t, err)
	assert.Equal(t, output, expectedOutput)

	output, err = flattenTreeBranch(inputDupe, "prefix")
	assert.NotNil(t, err)
	assert.Equal(t, "Found key collision \"prefixkey1\" while flattening", err.Error())
	assert.Nil(t, output)
}
